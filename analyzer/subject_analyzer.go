// analyzer/subject_analyzer.go
package analyzer

import (
	"fmt"
	"goPharma/gmailclient"
	"log"
	"regexp"
	"sync"

	"google.golang.org/api/gmail/v1"
)

// InvoiceData representa una factura filtrada, incluyendo su ID de mensaje.
type InvoiceData struct {
	MessageID      string
	NIT            string
	CompanyName    string
	InvoiceNumber  string
	Consecutive    string
	CommercialName string
}

// AnalyzeAndFilterSubjects escanea correos, los filtra con Regex y guarda los resultados en un CSV.
func AnalyzeAndFilterSubjects(srv *gmail.Service, csvFilename string) ([]InvoiceData, error) {
	log.Println("Iniciando Fase 1: Análisis de Asuntos...")

	// Expresión regular para validar y capturar las partes del asunto.
	// ^ - inicio de la línea
	// ([^;]+) - Grupo de captura 1: Uno o más caracteres que no son ';'
	// $ - final de la línea
	re := regexp.MustCompile(`^([^;]+);([^;]+);([^;]+);([^;]+);([^;]+)$`)

	// 1. Obtener la lista de TODOS los IDs de mensajes.
	// Una query vacía "" trae todos los correos. ¡Esto puede ser lento si tienes muchos!
	log.Println("Obteniendo lista de todos los mensajes (esto puede tardar)...")
	var allMessages []*gmail.Message
	pageToken := ""

	for {
		// Llamar a ListMessages con el pageToken para obtener la siguiente página de resultados
		// Es posible que necesites modificar ListMessages en tu paquete gmailclient
		// para aceptar un pageToken y un maxResults.
		// Por ejemplo: gmailclient.ListMessages(srv, query, pageToken, maxResults)
		// Para obtener el máximo permitido por solicitud, usa maxResults: 500
		messagesResponse, err := gmailclient.ListMessagesWithPagination(srv, "", pageToken)
		if err != nil {
			return nil, fmt.Errorf("no se pudo obtener la lista de mensajes: %w", err)
		}

		allMessages = append(allMessages, messagesResponse.Messages...)

		// Comprobar si hay un nextPageToken para continuar con la paginación
		if messagesResponse.NextPageToken == "" {
			break // No hay más páginas, salir del bucle
		}
		pageToken = messagesResponse.NextPageToken
	}
	log.Printf("Se encontraron %d mensajes en total. Analizando metadatos...", len(allMessages))

	var (
		filteredInvoicesMu sync.Mutex // Mutex para proteger filteredInvoices
		filteredInvoices   []InvoiceData
		wg                 sync.WaitGroup           // Para esperar a que todas las goroutines terminen
		messageIDs         = make(chan string, 100) // Canal para enviar los IDs de los mensajes
		results            = make(chan struct {
			Invoice InvoiceData
			Err     error
		}, 100) // Canal para recibir los resultados
	)

	const maxConcurrency = 3 // Número de goroutines concurrentes (ajustar según el límite de la API y recursos)

	// Iniciar las goroutines trabajadoras
	for range maxConcurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for msgID := range messageIDs {
				meta, err := gmailclient.GetMessageMetadata(srv, msgID)
				if err != nil {
					log.Printf("Advertencia: no se pudo obtener metadatos para el mensaje %s: %v", msgID, err)
					results <- struct {
						Invoice InvoiceData
						Err     error
					}{Invoice: InvoiceData{}, Err: err} // Enviar error al canal de resultados
					continue
				}

				found := false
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
							results <- struct {
								Invoice InvoiceData
								Err     error
							}{Invoice: invoice} // Enviar la factura al canal de resultados
							found = true
						}
						break
					}
				}
				if !found {
					// Si no se encontró un asunto o no coincidió, enviar un resultado vacío o nulo si lo manejas así
					results <- struct {
						Invoice InvoiceData
						Err     error
					}{Invoice: InvoiceData{}} // Indicar que no se encontró una factura válida
				}
			}
		}()
	}

	// Goroutine para enviar IDs de mensajes al canal
	go func() {
		for _, msg := range allMessages {
			messageIDs <- msg.Id
		}
		close(messageIDs) // Cerrar el canal de IDs una vez que todos han sido enviados
	}()

	// Goroutine para recopilar resultados
	go func() {
		processedCount := 0
		for res := range results {
			processedCount++
			if processedCount%100 == 0 {
				log.Printf("... procesando mensaje %d de %d (concurrente)", processedCount, len(allMessages))
			}
			if res.Err == nil && res.Invoice.MessageID != "" { // Solo agregar si no hay error y es una factura válida
				filteredInvoicesMu.Lock()
				filteredInvoices = append(filteredInvoices, res.Invoice)
				filteredInvoicesMu.Unlock()
			}
		}
	}()

	// Esperar a que todas las goroutines trabajadoras terminen
	wg.Wait()
	close(results) // Una vez que todos los trabajadores terminan, se puede cerrar el canal de resultados

	if len(filteredInvoices) == 0 {
		log.Println("No se encontraron asuntos que coincidan con el patrón de factura.")
		return nil, nil
	}

	if err := WriteToCSV(filteredInvoices, csvFilename); err != nil {
		return nil, fmt.Errorf("no se pudo escribir el archivo CSV: %w", err)
	}

	log.Printf("✅ Fase 1 completada. Se encontraron y guardaron %d facturas en '%s'", len(filteredInvoices), csvFilename)
	return filteredInvoices, nil
}
