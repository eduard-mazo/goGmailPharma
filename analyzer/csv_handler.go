// analyzer/csv_handler.go
package analyzer

import (
	"encoding/csv"
	"fmt"
	"os"
)

// WriteToCSV escribe los datos de las facturas filtradas a un archivo CSV.
func WriteToCSV(invoices []InvoiceData, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Escribir la cabecera
	headers := []string{"MessageID", "NIT", "CompanyName", "InvoiceNumber", "Consecutive", "CommercialName"}
	if err := writer.Write(headers); err != nil {
		return err
	}

	// Escribir los datos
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

// ReadFromCSV lee un archivo CSV y devuelve una lista de facturas para procesar.
func ReadFromCSV(filename string) ([]InvoiceData, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("no se puede abrir el archivo '%s'; Ejecuta primero el análisis sin la bandera -descargar", filename)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	if len(records) < 2 { // Menos de 2 filas significa que está vacío o solo tiene la cabecera
		return []InvoiceData{}, nil
	}

	var invoices []InvoiceData
	// Empezar desde el 1 para saltar la cabecera
	for _, record := range records[1:] {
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
