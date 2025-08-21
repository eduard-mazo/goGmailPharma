// main.go
package main

import (
	"flag"
	"fmt"
	"log"
	"sync"

	"goPharma/analyzer"
	"goPharma/gmailclient"
	"goPharma/processor"
)

const csvFilename = "facturas_filtradas.csv"

func main() {
	// Definir una bandera para controlar la descarga
	downloadFlag := flag.Bool("descargar", false, "Activa la descarga de facturas usando el CSV existente.")
	flag.Parse()

	// Crear el servicio de Gmail
	srv, err := gmailclient.NewService("credentials.json")
	if err != nil {
		log.Fatalf("Error al inicializar el servicio de Gmail: %v", err)
	}

	if *downloadFlag {
		// --- FASE 2: DESCARGAR ---
		log.Println("Iniciando Fase 2: Descarga de Facturas...")
		invoicesToProcess, err := analyzer.ReadFromCSV(csvFilename)
		if err != nil {
			log.Fatalf("Error al leer el archivo CSV: %v", err)
		}

		if len(invoicesToProcess) == 0 {
			log.Println("No hay facturas en el archivo CSV para procesar.")
			return
		}

		log.Printf("Se procesarán %d facturas desde '%s'.", len(invoicesToProcess), csvFilename)
		var wg sync.WaitGroup
		for _, invoice := range invoicesToProcess {
			wg.Add(1)
			go processor.ProcessInvoice(srv, invoice, &wg)
		}
		wg.Wait()

	} else {
		// --- FASE 1: ANÁLISIS ---
		// Esta fase siempre se ejecuta si no se especifica -descargar
		_, errAna := analyzer.AnalyzeAndFilterSubjects(srv, csvFilename)
		fmt.Print(errAna)
	}

	log.Println("🎉 Proceso completado.")
}
