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

// writeMessageIDsToCSV escribe una lista de IDs de mensaje a un archivo CSV.
// Ahora sobreescribe el archivo para asegurar que solo contenga los fallos de la ejecución actual.
func writeMessageIDsToCSV(messageIDs []string, filename string) error {
	file, err := os.Create(filename) // Usamos Create para truncar el archivo si ya existe.
	if err != nil {
		return fmt.Errorf("no se pudo crear el archivo de pendientes '%s': %w", filename, err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	if err := writer.Write([]string{"MessageID"}); err != nil {
		return err
	}

	for _, id := range messageIDs {
		if err := writer.Write([]string{id}); err != nil {
			log.Printf("Advertencia: no se pudo escribir el MessageID %s al archivo de pendientes: %v", id, err)
		}
	}
	return nil
}

// AnalyzeAndFilterSubjects escanea todos los correos, los filtra por asunto y guarda los resultados.
func AnalyzeAndFilterSubjects(srv *gmail.Service, csvFilename string, pendingCsvFilename string) ([]InvoiceData, error) {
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
			break
		}
		pageToken = resp.NextPageToken
	}
	log.Printf("Se encontraron %d mensajes en total.", len(allMessages))

	if len(allMessages) == 0 {
		log.Println("No se encontraron mensajes en la cuenta.")
		return nil, nil
	}

	// Procesa los IDs de mensajes obtenidos.
	filteredInvoices, failedIDs, err := processMessageIDs(srv, allMessages)
	if err != nil {
		return nil, err // El error ya viene formateado desde la función interna.
	}

	// Guarda los IDs que fallaron durante la obtención de metadatos.
	if len(failedIDs) > 0 {
		log.Printf("%d mensajes fallaron. Guardando IDs en '%s' para reintento.", len(failedIDs), pendingCsvFilename)
		if err := writeMessageIDsToCSV(failedIDs, pendingCsvFilename); err != nil {
			log.Printf("CRÍTICO: No se pudo guardar el archivo de metadatos pendientes: %v", err)
		}
	}

	// Guarda las facturas procesadas con éxito.
	if len(filteredInvoices) > 0 {
		log.Printf("Se encontraron y procesaron %d facturas.", len(filteredInvoices))
		if err := WriteToCSV(filteredInvoices, csvFilename); err != nil {
			return nil, fmt.Errorf("no se pudo escribir el archivo CSV principal '%s': %w", csvFilename, err)
		}
		log.Printf("✅ Se guardaron %d facturas en '%s'", len(filteredInvoices), csvFilename)
	} else {
		log.Println("No se encontraron asuntos que coincidan con el patrón de factura.")
	}

	return filteredInvoices, nil
}

// RetryPendingMetadata procesa los message IDs desde el archivo de pendientes.
func RetryPendingMetadata(srv *gmail.Service, pendingCsvPath string, outputCsvPath string) error {
	pendingIDs, err := ReadMessageIDsFromCSV(pendingCsvPath)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("El archivo de metadatos pendientes '%s' no existe. No hay nada que reintentar.", pendingCsvPath)
			return nil
		}
		return fmt.Errorf("error al leer el archivo de pendientes: %w", err)
	}

	if len(pendingIDs) == 0 {
		log.Printf("No hay metadatos pendientes en '%s' para procesar.", pendingCsvPath)
		return nil
	}

	log.Printf("Se reintentará la obtención de metadatos para %d mensajes.", len(pendingIDs))

	// Convertimos los IDs de string a *gmail.Message para reutilizar la lógica.
	var messagesToProcess []*gmail.Message
	for _, id := range pendingIDs {
		messagesToProcess = append(messagesToProcess, &gmail.Message{Id: id})
	}

	successful, failed, err := processMessageIDs(srv, messagesToProcess)
	if err != nil {
		return err
	}

	// Actualiza el archivo de pendientes con los que volvieron a fallar.
	if len(failed) > 0 {
		log.Printf("%d mensajes volvieron a fallar. Actualizando '%s'.", len(failed), pendingCsvPath)
		if err := writeMessageIDsToCSV(failed, pendingCsvPath); err != nil {
			log.Printf("CRÍTICO: No se pudo actualizar el archivo de pendientes: %v", err)
		}
	} else {
		// Si todos fueron exitosos, eliminamos el archivo de pendientes.
		log.Println("Todos los metadatos pendientes se procesaron correctamente.")
		os.Remove(pendingCsvPath)
	}

	// Añade los resultados exitosos al archivo CSV principal.
	if len(successful) > 0 {
		log.Printf("Se recuperaron %d facturas. Añadiendo a '%s'.", len(successful), outputCsvPath)
		if err := AppendToCSV(successful, outputCsvPath); err != nil {
			return fmt.Errorf("no se pudo añadir al archivo CSV principal: %w", err)
		}
	}

	return nil
}

// processMessageIDs es la lógica central para obtener y parsear metadatos de forma concurrente.
func processMessageIDs(srv *gmail.Service, messages []*gmail.Message) (successful []InvoiceData, failed []string, err error) {
	re := regexp.MustCompile(`^([^;]+);([^;]+);([^;]+);([^;]+);([^;]+)$`)

	var (
		successfulInvoicesMu sync.Mutex
		failedMessagesMu     sync.Mutex
		wg                   sync.WaitGroup
		messagesChan         = make(chan *gmail.Message, 100)
	)

	const maxConcurrency = 10 // Número de workers concurrentes.

	// Inicia los workers.
	for i := 0; i < maxConcurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for msg := range messagesChan {
				meta, err := gmailclient.GetMessageMetadata(srv, msg.Id)
				if err != nil {
					log.Printf("ADVERTENCIA: Falló la obtención de metadatos para %s: %v. Se reintentará más tarde.", msg.Id, err)
					failedMessagesMu.Lock()
					failed = append(failed, msg.Id)
					failedMessagesMu.Unlock()
					continue
				}

				subjectFound := false
				for _, h := range meta.Payload.Headers {
					if h.Name == "Subject" {
						subjectFound = true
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
							successfulInvoicesMu.Lock()
							successful = append(successful, invoice)
							successfulInvoicesMu.Unlock()
						}
						break
					}
				}
				if !subjectFound {
					log.Printf("Advertencia: no se encontró cabecera 'Subject' para el mensaje %s.", msg.Id)
				}
			}
		}()
	}

	// Envía los mensajes a los workers.
	for _, msg := range messages {
		messagesChan <- msg
	}
	close(messagesChan)

	wg.Wait()
	return successful, failed, nil
}
