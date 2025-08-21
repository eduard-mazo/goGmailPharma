// main.go
package main

import (
	"fmt"
	"log"
	"os"
	"sync"

	"goPharma/analyzer"
	"goPharma/gmailclient"
	"goPharma/processor"

	"github.com/spf13/cobra"
	"google.golang.org/api/gmail/v1"
)

const (
	filteredInvoicesCSV = "facturas_filtradas.csv"
	pendingMetadataCSV  = "metadata_pendientes.csv"
	pendingDownloadsCSV = "descargas_pendientes.csv"
)

var srv *gmail.Service

// rootCmd is the base command for the entire application.
var rootCmd = &cobra.Command{
	Use:   "goPharma",
	Short: "Una herramienta para analizar y descargar facturas desde Gmail.",
	Long: `goPharma es una aplicación CLI que interactúa con la API de Gmail para
filtrar correos de facturas, guardar sus metadatos y descargar los adjuntos XML.`,
	// PersistentPreRun initializes the Gmail service before any command is executed.
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		var err error
		srv, err = gmailclient.NewService("credentials.json")
		if err != nil {
			log.Fatalf("Error al inicializar el servicio de Gmail: %v", err)
		}
	},
}

// analyzeCmd defines the "analyze" command.
var analyzeCmd = &cobra.Command{
	Use:   "analyze",
	Short: "Analiza los asuntos de los correos y filtra las facturas.",
	Long: `Escanea todos los correos, filtra los que parecen facturas según su asunto,
y guarda los resultados en 'facturas_filtradas.csv'. Los correos que fallen
durante el análisis se guardarán en 'metadata_pendientes.csv'.`,
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Iniciando Fase 1: Análisis de Asuntos ---")
		_, err := analyzer.AnalyzeAndFilterSubjects(srv, filteredInvoicesCSV, pendingMetadataCSV)
		if err != nil {
			log.Fatalf("Ocurrió un error crítico durante la fase de análisis: %v", err)
		}
		log.Println("🎉 Proceso de análisis completado.")
	},
}

// downloadCmd defines the "download" command.
var downloadCmd = &cobra.Command{
	Use:   "download",
	Short: "Descarga los adjuntos de las facturas listadas en el CSV.",
	Long:  `Lee 'facturas_filtradas.csv' y descarga el archivo .zip para cada factura.`,
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Iniciando Fase 2: Descarga de Facturas ---")
		processInvoices(filteredInvoicesCSV)
		log.Println("🎉 Proceso de descarga completado.")
	},
}

// retryCmd is the base command for all retry operations.
var retryCmd = &cobra.Command{
	Use:   "retry",
	Short: "Reintenta operaciones que fallaron previamente.",
	Long:  `Permite procesar los archivos CSV de tareas pendientes (metadatos o descargas).`,
}

// retryMetadataCmd defines the "retry metadata" command.
var retryMetadataCmd = &cobra.Command{
	Use:   "metadata",
	Short: "Reintenta obtener los metadatos de los correos que fallaron.",
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Reintentando obtención de metadatos pendientes ---")
		// NOTE: This requires a new function similar to AnalyzeAndFilterSubjects
		// but that reads message IDs from the pending file instead of listing all messages.
		log.Printf("Funcionalidad para reintentar desde '%s' no está completamente implementada.", pendingMetadataCSV)
		log.Println("Para implementarla, se necesitaría una función que lea los IDs de 'metadata_pendientes.csv' y los procese.")
	},
}

// retryDownloadsCmd defines the "retry downloads" command.
var retryDownloadsCmd = &cobra.Command{
	Use:   "downloads",
	Short: "Reintenta descargar las facturas que fallaron.",
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Reintentando descargas de facturas pendientes ---")
		processInvoices(pendingDownloadsCSV)
		log.Println("🎉 Proceso de reintento de descargas completado.")
	},
}

// processInvoices is a shared helper function for downloading invoices from a given CSV file.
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
		if err := analyzer.WriteToCSV(failedDownloads, pendingDownloadsCSV); err != nil {
			log.Printf("CRÍTICO: No se pudo guardar el archivo de descargas pendientes: %v", err)
		}
	}
}

// The init function sets up the command structure.
func init() {
	rootCmd.AddCommand(analyzeCmd, downloadCmd, retryCmd)
	retryCmd.AddCommand(retryMetadataCmd, retryDownloadsCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		os.Exit(1)
	}
}
