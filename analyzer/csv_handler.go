// analyzer/csv_handler.go
package analyzer

import (
	"encoding/csv"
	"fmt"
	"log"
	"os"
)

// InvoiceData represents a single filtered invoice.
type InvoiceData struct {
	MessageID      string
	NIT            string
	CompanyName    string
	InvoiceNumber  string
	Consecutive    string
	CommercialName string
}

// WriteToCSV writes a slice of InvoiceData to a CSV file.
func WriteToCSV(invoices []InvoiceData, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("no se pudo crear el archivo '%s': %w", filename, err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Write header
	headers := []string{"MessageID", "NIT", "CompanyName", "InvoiceNumber", "Consecutive", "CommercialName"}
	if err := writer.Write(headers); err != nil {
		return err
	}

	// Write invoice data
	for _, invoice := range invoices {
		row := []string{
			invoice.MessageID,
			invoice.NIT,
			invoice.CompanyName,
			invoice.InvoiceNumber,
			invoice.Consecutive,
			invoice.CommercialName,
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	return nil
}

// ReadFromCSV reads an invoice CSV file and returns a slice of InvoiceData.
func ReadFromCSV(filename string) ([]InvoiceData, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err // The error is handled by the caller, os.IsNotExist
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	// If the file is empty or only has a header
	if len(records) < 2 {
		return []InvoiceData{}, nil
	}

	var invoices []InvoiceData
	// Start from index 1 to skip the header row
	for _, record := range records[1:] {
		if len(record) < 6 {
			log.Printf("Advertencia: Se encontró una fila con menos de 6 columnas en '%s', será ignorada.", filename)
			continue
		}
		invoice := InvoiceData{
			MessageID:      record[0],
			NIT:            record[1],
			CompanyName:    record[2],
			InvoiceNumber:  record[3],
			Consecutive:    record[4],
			CommercialName: record[5],
		}
		invoices = append(invoices, invoice)
	}

	return invoices, nil
}
