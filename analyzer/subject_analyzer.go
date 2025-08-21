// analyzer/subject_analyzer.go
package analyzer

import (
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"regexp"
	"sync"

	"goPharma/gmailclient"

	"google.golang.org/api/gmail/v1"
)

// This helper function is moved here from the main package to avoid circular dependencies.
func writeMessageIDsToCSV(messageIDs []string, filename string) error {
	file, err := os.OpenFile(filename, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("no se pudo abrir o crear el archivo de pendientes '%s': %w", filename, err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Write header only if the file is new/empty
	stat, _ := file.Stat()
	if stat != nil && stat.Size() == 0 {
		if err := writer.Write([]string{"MessageID"}); err != nil {
			return err
		}
	}

	for _, id := range messageIDs {
		if err := writer.Write([]string{id}); err != nil {
			// Log the error but continue trying to write others
			log.Printf("Advertencia: no se pudo escribir el MessageID %s al archivo de pendientes: %v", id, err)
		}
	}
	return nil
}

// AnalyzeAndFilterSubjects scans all emails, filters them by subject, and saves the results.
// It now correctly handles failed metadata fetches.
func AnalyzeAndFilterSubjects(srv *gmail.Service, csvFilename string, pendingCsvFilename string) ([]InvoiceData, error) {
	log.Println("Iniciando Fase 1: Análisis de Asuntos...")

	// Regex to capture the parts of the subject line.
	re := regexp.MustCompile(`^([^;]+);([^;]+);([^;]+);([^;]+);([^;]+)$`)

	log.Println("Obteniendo la lista completa de mensajes (esto puede tardar)...")
	var allMessages []*gmail.Message
	pageToken := ""
	for {
		resp, err := gmailclient.ListMessagesWithPagination(srv, "", pageToken)
		if err != nil {
			return nil, fmt.Errorf("no se pudo obtener la lista de mensajes: %w", err)
		}
		allMessages = append(allMessages, resp.Messages...)
		if resp.NextPageToken == "" {
			break // No more pages
		}
		pageToken = resp.NextPageToken
	}
	log.Printf("Se encontraron %d mensajes en total. Analizando metadatos...", len(allMessages))

	var (
		filteredInvoicesMu sync.Mutex
		pendingMessagesMu  sync.Mutex
		filteredInvoices   []InvoiceData
		pendingMessageIDs  []string
		wg                 sync.WaitGroup
		messageIDsChan     = make(chan string, 100)
		resultsChan        = make(chan InvoiceData, 100) // CORRECTED: No 'analyzer.' prefix
		collectorWg        sync.WaitGroup
	)

	const maxConcurrency = 10 // Number of concurrent workers. Adjust based on API limits.

	// Start worker goroutines to fetch metadata.
	for i := 0; i < maxConcurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for msgID := range messageIDsChan {
				meta, err := gmailclient.GetMessageMetadata(srv, msgID)
				if err != nil {
					log.Printf("ADVERTENCIA: Falló la obtención de metadatos para %s: %v. Se agregará a pendientes.", msgID, err)
					pendingMessagesMu.Lock()
					pendingMessageIDs = append(pendingMessageIDs, msgID)
					pendingMessagesMu.Unlock()
					continue // Skip to the next message
				}

				for _, h := range meta.Payload.Headers {
					if h.Name == "Subject" {
						matches := re.FindStringSubmatch(h.Value)
						if len(matches) == 6 {
							invoice := InvoiceData{
								MessageID:      meta.Id,
								NIT:            matches[1],
								CompanyName:    matches[2],
								InvoiceNumber:  matches[3],
								Consecutive:    matches[4],
								CommercialName: matches[5],
							}
							resultsChan <- invoice
						}
						break // Found subject, no need to check other headers
					}
				}
			}
		}()
	}

	// Start a goroutine to send all message IDs to the workers.
	go func() {
		for _, msg := range allMessages {
			messageIDsChan <- msg.Id
		}
		close(messageIDsChan)
	}()

	// Start a goroutine to collect all the valid results.
	collectorWg.Add(1)
	go func() {
		defer collectorWg.Done()
		for invoice := range resultsChan {
			filteredInvoicesMu.Lock()
			filteredInvoices = append(filteredInvoices, invoice)
			filteredInvoicesMu.Unlock()
		}
	}()

	// Wait for all workers to finish processing.
	wg.Wait()
	// Once workers are done, we can safely close the results channel.
	close(resultsChan)
	// Wait for the collector to finish gathering all results.
	collectorWg.Wait()

	// After processing, check if any messages failed and save them.
	if len(pendingMessageIDs) > 0 {
		log.Printf("%d mensajes fallaron durante la obtención de metadatos. Guardando IDs en '%s'.", len(pendingMessageIDs), pendingCsvFilename)
		if err := writeMessageIDsToCSV(pendingMessageIDs, pendingCsvFilename); err != nil {
			// Log this as a critical warning, as it means we lost track of failed items.
			log.Printf("CRÍTICO: No se pudo guardar el archivo de metadatos pendientes: %v", err)
		}
	}

	if len(filteredInvoices) == 0 {
		log.Println("No se encontraron asuntos que coincidan con el patrón de factura.")
		return nil, nil
	}

	// Write successfully processed invoices to the main CSV file.
	if err := WriteToCSV(filteredInvoices, csvFilename); err != nil {
		return nil, fmt.Errorf("no se pudo escribir el archivo CSV principal '%s': %w", csvFilename, err)
	}

	log.Printf("✅ Fase 1 completada. Se encontraron y guardaron %d facturas en '%s'", len(filteredInvoices), csvFilename)
	return filteredInvoices, nil
}
