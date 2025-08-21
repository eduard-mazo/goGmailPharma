// processor/invoice.go
package processor

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"goPharma/analyzer"
	"goPharma/gmailclient"

	"google.golang.org/api/gmail/v1"
)

const outputDir = "facturas_xml"

// ProcessInvoice se ejecuta por cada factura de la lista filtrada.
func ProcessInvoice(srv *gmail.Service, invoiceData analyzer.InvoiceData, wg *sync.WaitGroup) {
	defer wg.Done()

	log.Printf("Procesando: [NIT: %s] [Factura: %s]", invoiceData.NIT, invoiceData.InvoiceNumber)

	// 1. Obtener el mensaje completo para encontrar el adjunto.
	msg, err := gmailclient.GetMessageFull(srv, invoiceData.MessageID)
	if err != nil {
		log.Printf("Error al obtener el correo completo para factura %s: %v", invoiceData.InvoiceNumber, err)
		return
	}

	// 2. Buscar el adjunto .zip
	attachmentId, _, err := FindZipAttachment(msg)
	if err != nil {
		log.Printf("Error al buscar adjunto para factura %s: %v", invoiceData.InvoiceNumber, err)
		return
	}

	// 3. Descargar el adjunto
	zipData, err := gmailclient.GetAttachment(srv, invoiceData.MessageID, attachmentId)
	if err != nil {
		log.Printf("Error al descargar adjunto para factura %s: %v", invoiceData.InvoiceNumber, err)
		return
	}

	// 4. Descomprimir y guardar el XML
	invoiceDataPtr := analyzer.InvoiceData(invoiceData)
	if err := UnzipAndSaveXML(zipData, &invoiceDataPtr); err != nil {
		log.Printf("Error al guardar XML de factura %s: %v", invoiceData.InvoiceNumber, err)
	}
}

// FindZipAttachment busca el ID y nombre de un archivo .zip adjunto dentro de un mensaje.
func FindZipAttachment(msg *gmail.Message) (id, filename string, err error) {
	// A veces el adjunto está en el nivel superior de partes
	if msg.Payload != nil {
		for _, part := range msg.Payload.Parts {
			if strings.HasSuffix(strings.ToLower(part.Filename), ".zip") && part.Body != nil && part.Body.AttachmentId != "" {
				return part.Body.AttachmentId, part.Filename, nil
			}
		}
	}
	// Si no se encuentra, podría estar en un nivel más profundo (no es común para estos correos, pero es una buena práctica)
	return "", "", fmt.Errorf("no se encontró un archivo .zip adjunto")
}

// UnzipAndSaveXML guarda el XML de la factura, clasificándolo por NIT.
func UnzipAndSaveXML(zipData []byte, data *analyzer.InvoiceData) error {
	zipReader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return fmt.Errorf("no se pudo leer el zip: %w", err)
	}

	// Crear el subdirectorio para el NIT si no existe
	nitDir := filepath.Join(outputDir, data.NIT)
	if err := os.MkdirAll(nitDir, 0755); err != nil {
		return fmt.Errorf("no se pudo crear el directorio para el NIT %s: %w", data.NIT, err)
	}

	for _, f := range zipReader.File {
		if strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
			xmlFile, err := f.Open()
			if err != nil {
				return fmt.Errorf("no se pudo abrir el XML '%s' del zip: %w", f.Name, err)
			}
			defer xmlFile.Close()

			outputPath := filepath.Join(nitDir, fmt.Sprintf("%s.xml", data.InvoiceNumber))
			outputFile, err := os.Create(outputPath)
			if err != nil {
				return fmt.Errorf("no se pudo crear archivo de salida '%s': %w", outputPath, err)
			}
			defer outputFile.Close()

			if _, err := io.Copy(outputFile, xmlFile); err != nil {
				return fmt.Errorf("no se pudo escribir en archivo '%s': %w", outputPath, err)
			}

			log.Printf(" -> ¡Éxito! XML guardado en: %s", outputPath)
			return nil // Salir después de procesar el primer XML encontrado
		}
	}

	return fmt.Errorf("no se encontró archivo .xml en el zip para factura %s", data.InvoiceNumber)
}
