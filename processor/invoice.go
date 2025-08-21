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

	"goPharma/analyzer"
	"goPharma/gmailclient"

	"google.golang.org/api/gmail/v1"
)

const outputDir = "facturas_xml"

// ProcessInvoice handles the download and extraction of a single invoice attachment.
// It now returns an error to indicate failure.
func ProcessInvoice(srv *gmail.Service, invoiceData analyzer.InvoiceData) error {
	log.Printf("Procesando: [NIT: %s] [Factura: %s]", invoiceData.NIT, invoiceData.InvoiceNumber)

	// 1. Get the full message to find attachment details.
	msg, err := gmailclient.GetMessageFull(srv, invoiceData.MessageID)
	if err != nil {
		return fmt.Errorf("al obtener el correo completo para factura %s: %w", invoiceData.InvoiceNumber, err)
	}

	// 2. Find the .zip attachment within the message.
	attachmentId, _, err := FindZipAttachment(msg)
	if err != nil {
		return fmt.Errorf("al buscar adjunto para factura %s: %w", invoiceData.InvoiceNumber, err)
	}

	// 3. Download the attachment data.
	zipData, err := gmailclient.GetAttachment(srv, invoiceData.MessageID, attachmentId)
	if err != nil {
		return fmt.Errorf("al descargar adjunto para factura %s: %w", invoiceData.InvoiceNumber, err)
	}

	// 4. Unzip the data and save the XML file.
	if err := UnzipAndSaveXML(zipData, &invoiceData); err != nil {
		return fmt.Errorf("al guardar XML de factura %s: %w", invoiceData.InvoiceNumber, err)
	}

	return nil // Success
}

// FindZipAttachment searches for a .zip file attachment in a Gmail message.
func FindZipAttachment(msg *gmail.Message) (id, filename string, err error) {
	if msg.Payload != nil {
		// Attachments are usually in the top-level parts.
		for _, part := range msg.Payload.Parts {
			if strings.HasSuffix(strings.ToLower(part.Filename), ".zip") && part.Body != nil && part.Body.AttachmentId != "" {
				return part.Body.AttachmentId, part.Filename, nil
			}
		}
	}
	return "", "", fmt.Errorf("no se encontró un archivo .zip adjunto")
}

// UnzipAndSaveXML extracts an XML file from zip data and saves it to a structured directory.
func UnzipAndSaveXML(zipData []byte, data *analyzer.InvoiceData) error {
	zipReader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return fmt.Errorf("no se pudo leer el archivo zip: %w", err)
	}

	// Create a subdirectory for the provider's NIT if it doesn't exist.
	nitDir := filepath.Join(outputDir, data.NIT)
	if err := os.MkdirAll(nitDir, 0755); err != nil {
		return fmt.Errorf("no se pudo crear el directorio para el NIT %s: %w", data.NIT, err)
	}

	// Find the first .xml file in the zip archive.
	for _, f := range zipReader.File {
		if strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
			xmlFile, err := f.Open()
			if err != nil {
				return fmt.Errorf("no se pudo abrir el archivo XML '%s' desde el zip: %w", f.Name, err)
			}
			defer xmlFile.Close()

			outputPath := filepath.Join(nitDir, fmt.Sprintf("%s.xml", data.InvoiceNumber))
			outputFile, err := os.Create(outputPath)
			if err != nil {
				return fmt.Errorf("no se pudo crear el archivo de salida '%s': %w", outputPath, err)
			}
			defer outputFile.Close()

			if _, err := io.Copy(outputFile, xmlFile); err != nil {
				return fmt.Errorf("no se pudo escribir en el archivo de salida '%s': %w", outputPath, err)
			}

			log.Printf(" -> ¡Éxito! XML guardado en: %s", outputPath)
			return nil // Success, exit after processing the first XML found.
		}
	}

	return fmt.Errorf("no se encontró un archivo .xml en el zip para la factura %s", data.InvoiceNumber)
}
