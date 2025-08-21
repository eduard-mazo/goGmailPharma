// main.go
package main

import (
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

// rootCmd es el comando base para toda la aplicación.
var rootCmd = &cobra.Command{
	Use:   "goPharma",
	Short: "Una herramienta para analizar y descargar facturas desde Gmail.",
	Long: `goPharma es una aplicación CLI que interactúa con la API de Gmail para
filtrar correos de facturas, guardar sus metadatos y descargar los adjuntos XML.`,
	// PersistentPreRun inicializa el servicio de Gmail antes de ejecutar cualquier comando.
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		var err error
		srv, err = gmailclient.NewService("credentials.json")
		if err != nil {
			log.Fatalf("Error al inicializar el servicio de Gmail: %v", err)
		}
	},
}

// analyzeCmd define el comando "analyze".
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

// downloadCmd define el comando "download".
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

// retryCmd es el comando base para todas las operaciones de reintento.
var retryCmd = &cobra.Command{
	Use:   "retry",
	Short: "Reintenta operaciones que fallaron previamente.",
	Long:  `Permite procesar los archivos CSV de tareas pendientes (metadatos o descargas).`,
}

// retryMetadataCmd define el comando "retry metadata".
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

// retryDownloadsCmd define el comando "retry downloads".
var retryDownloadsCmd = &cobra.Command{
	Use:   "downloads",
	Short: "Reintenta descargar las facturas que fallaron.",
	Run: func(cmd *cobra.Command, args []string) {
		log.Println("--- Reintentando descargas de facturas pendientes ---")
		processInvoices(pendingDownloadsCSV)
		log.Println("🎉 Proceso de reintento de descargas completado.")
	},
}

// processInvoices es una función de ayuda compartida para descargar facturas desde un archivo CSV.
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

	var (
		wg              sync.WaitGroup
		failedDownloads []analyzer.InvoiceData
		failedMu        sync.Mutex
	)

	// Limpiamos el archivo de pendientes antes de empezar para no acumular fallos de ejecuciones anteriores.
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
		// Usamos Append en lugar de Write para asegurar que si el archivo existe, no se sobrescriba.
		if err := analyzer.AppendToCSV(failedDownloads, pendingDownloadsCSV); err != nil {
			log.Printf("CRÍTICO: No se pudo guardar el archivo de descargas pendientes: %v", err)
		}
	}
}

// La función init configura la estructura de comandos.
func init() {
	rootCmd.AddCommand(analyzeCmd, downloadCmd, retryCmd)
	retryCmd.AddCommand(retryMetadataCmd, retryDownloadsCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		// Cobra ya imprime el error, por lo que una salida limpia es suficiente.
		os.Exit(1)
	}
}
