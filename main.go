// main.go
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	"goPharma/analyzer"
	"goPharma/excelgenerator"
	"goPharma/gmailclient"
	"goPharma/processor"

	"github.com/spf13/cobra"
	"google.golang.org/api/gmail/v1"
)

const (
	filteredInvoicesCSV  = "facturas_filtradas.csv"
	pendingMetadataCSV   = "metadata_pendientes.csv"
	pendingDownloadsCSV  = "descargas_pendientes.csv"
	xmlOutputDir         = "facturas_xml"
	finalExcelReportFile = "reporte_productos.xlsx"
)

var srv *gmail.Service

// ... (rootCmd, analyzeCmd, downloadCmd, retryCmd y sus subcomandos permanecen igual) ...
var rootCmd = &cobra.Command{
	Use:   "goPharma",
	Short: "Una herramienta para analizar y descargar facturas desde Gmail.",
	Long: `goPharma es una aplicación CLI que interactúa con la API de Gmail para
filtrar correos de facturas, guardar sus metadatos y descargar los adjuntos XML.`,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		var err error
		srv, err = gmailclient.NewService("credentials.json")
		if err != nil {
			log.Fatalf("Error al inicializar el servicio de Gmail: %v", err)
		}
	},
}

var analyzeCmd = &cobra.Command{
	Use:   "analyze",
	Short: "Analiza los asuntos de los correos y filtra las facturas.",
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Iniciando Fase 1: Análisis de Asuntos ---")
		_, err := analyzer.AnalyzeAndFilterSubjects(srv, filteredInvoicesCSV, pendingMetadataCSV)
		if err != nil {
			log.Fatalf("Ocurrió un error crítico durante la fase de análisis: %v", err)
		}
		log.Println("🎉 Proceso de análisis completado.")
	},
}

var downloadCmd = &cobra.Command{
	Use:   "download",
	Short: "Descarga los adjuntos de las facturas listadas en el CSV.",
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Iniciando Fase 2: Descarga de Facturas ---")
		processInvoices(filteredInvoicesCSV)
		log.Println("🎉 Proceso de descarga completado.")
	},
}

// processCmd define el nuevo comando "process".
var processCmd = &cobra.Command{
	Use:   "process",
	Short: "Procesa los XML descargados y genera un reporte en Excel.",
	Long:  `Lee 'facturas_filtradas.csv', busca los XML correspondientes, extrae los detalles de los productos y los consolida en 'reporte_productos.xlsx'.`,
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Iniciando Fase 3: Procesamiento de XML a Excel ---")
		processXMLsToExcel(filteredInvoicesCSV)
		log.Println("🎉 Proceso de generación de reporte completado.")
	},
}

var retryCmd = &cobra.Command{
	Use:   "retry",
	Short: "Reintenta operaciones que fallaron previamente.",
}

var retryMetadataCmd = &cobra.Command{
	Use:   "metadata",
	Short: "Reintenta obtener los metadatos de los correos que fallaron.",
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Reintentando obtención de metadatos pendientes ---")
		if err := analyzer.RetryPendingMetadata(srv, pendingMetadataCSV, filteredInvoicesCSV); err != nil {
			log.Fatalf("Error crítico durante el reintento de metadatos: %v", err)
		}
		log.Println("🎉 Proceso de reintento de metadatos completado.")
	},
}

var retryDownloadsCmd = &cobra.Command{
	Use:   "downloads",
	Short: "Reintenta descargar las facturas que fallaron.",
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Reintentando descargas de facturas pendientes ---")
		processInvoices(pendingDownloadsCSV)
		log.Println("🎉 Proceso de reintento de descargas completado.")
	},
}

// processXMLsToExcel es la función principal para la nueva funcionalidad.
func processXMLsToExcel(csvPath string) {
	invoicesToProcess, err := analyzer.ReadFromCSV(csvPath)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("El archivo '%s' no existe. Ejecuta 'analyze' y 'download' primero.", csvPath)
			return
		}
		log.Fatalf("Error al leer el archivo CSV '%s': %v", csvPath, err)
	}

	if len(invoicesToProcess) == 0 {
		log.Printf("No hay facturas en '%s' para procesar.", csvPath)
		return
	}

	log.Printf("Se procesarán los XML de %d facturas.", len(invoicesToProcess))

	var allProductLines []excelgenerator.ProductData
	var productMu sync.Mutex
	var wg sync.WaitGroup

	for _, invoice := range invoicesToProcess {
		wg.Add(1)
		go func(inv analyzer.InvoiceData) {
			defer wg.Done()
			xmlPath := filepath.Join(xmlOutputDir, inv.NIT, fmt.Sprintf("%s.xml", inv.InvoiceNumber))

			if _, err := os.Stat(xmlPath); os.IsNotExist(err) {
				log.Printf("ADVERTENCIA: No se encontró el archivo XML para la factura %s en la ruta '%s'. Se omitirá.", inv.InvoiceNumber, xmlPath)
				return
			}

			products, err := processor.ParseInvoiceXML(xmlPath)
			if err != nil {
				log.Printf("ERROR al parsear el XML de la factura %s: %v", inv.InvoiceNumber, err)
				return
			}

			log.Printf(" -> Se extrajeron %d productos de la factura %s", len(products), inv.InvoiceNumber)

			productMu.Lock()
			for _, p := range products {
				allProductLines = append(allProductLines, excelgenerator.ProductData{
					ProviderNIT:        inv.NIT,
					ProviderName:       inv.CompanyName,
					InvoiceNumber:      inv.InvoiceNumber,
					ProductCode:        p.Code, // Pasar el nuevo campo
					ProductDescription: p.Description,
					Quantity:           p.Quantity,
					UnitPrice:          p.UnitPrice,
					TotalLineAmount:    p.Total,
					Properties:         p.Properties, // Pasar el nuevo mapa
				})
			}
			productMu.Unlock()
		}(invoice)
	}
	wg.Wait()

	if len(allProductLines) == 0 {
		log.Println("No se pudo extraer información de productos de ningún archivo XML.")
		return
	}

	log.Printf("Se extrajo un total de %d líneas de productos. Creando archivo Excel...", len(allProductLines))
	if err := excelgenerator.CreateProductExcel(allProductLines, finalExcelReportFile); err != nil {
		log.Fatalf("CRÍTICO: No se pudo crear el archivo Excel: %v", err)
	}

	log.Printf("✅ Reporte de Excel generado exitosamente en '%s'", finalExcelReportFile)
}

// La función init configura la estructura de comandos.
func init() {
	// Se añade el nuevo comando 'process'
	rootCmd.AddCommand(analyzeCmd, downloadCmd, processCmd, retryCmd)
	retryCmd.AddCommand(retryMetadataCmd, retryDownloadsCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// ... (la función processInvoices para el comando download permanece igual) ...
func processInvoices(csvPath string) {
	invoicesToProcess, err := analyzer.ReadFromCSV(csvPath)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("El archivo '%s' no existe. No hay nada que procesar.", csvPath)
			return
		}
		log.Fatalf("Error al leer el archivo CSV '%s': %v", csvPath, err)
	}

	if len(invoicesToProcess) == 0 {
		log.Printf("No hay facturas en '%s' para procesar.", csvPath)
		return
	}

	log.Printf("Se procesarán %d facturas desde '%s'.", len(invoicesToProcess), csvPath)

	var wg sync.WaitGroup
	var failedDownloads []analyzer.InvoiceData
	var failedMu sync.Mutex

	if err := os.Remove(pendingDownloadsCSV); err != nil && !os.IsNotExist(err) {
		log.Printf("Advertencia: no se pudo limpiar el archivo de descargas pendientes anterior: %v", err)
	}

	for _, invoice := range invoicesToProcess {
		wg.Add(1)
		go func(inv analyzer.InvoiceData) {
			defer wg.Done()
			if err := processor.ProcessInvoice(srv, inv); err != nil {
				log.Printf("ERROR procesando factura %s: %v. Se agregará a pendientes.", inv.InvoiceNumber, err)
				failedMu.Lock()
				failedDownloads = append(failedDownloads, inv)
				failedMu.Unlock()
			}
		}(invoice)
	}
	wg.Wait()

	if len(failedDownloads) > 0 {
		log.Printf("%d descargas fallaron. Guardando en '%s' para un reintento.", len(failedDownloads), pendingDownloadsCSV)
		if err := analyzer.AppendToCSV(failedDownloads, pendingDownloadsCSV); err != nil {
			log.Printf("CRÍTICO: No se pudo guardar el archivo de descargas pendientes: %v", err)
		}
	}
}
