// excelgenerator/excel_writer.go
package excelgenerator

import (
	"fmt"

	"github.com/xuri/excelize/v2"
)

// ProductData es la estructura de datos consolidada para escribir en el Excel.
type ProductData struct {
	ProviderNIT        string
	ProviderName       string
	InvoiceNumber      string
	ProductDescription string
	Quantity           float64
	UnitPrice          float64
	TotalLineAmount    float64
	Code               string
}

// CreateProductExcel crea un archivo Excel a partir de una lista de productos.
func CreateProductExcel(data []ProductData, outputPath string) error {
	f := excelize.NewFile()
	defer f.Close()

	sheetName := "Productos"
	index, err := f.NewSheet(sheetName)
	if err != nil {
		return fmt.Errorf("no se pudo crear la hoja de cálculo: %w", err)
	}

	// Definir la cabecera
	headers := []string{
		"NIT Proveedor", "Razón Social", "N° Factura", "Descripción Producto",
		"Cantidad", "Precio Unitario", "Precio Total Línea", "Codigo Producto",
	}
	for i, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheetName, cell, header)
	}

	// Escribir los datos de los productos
	for i, product := range data {
		row := i + 2 // Empezar desde la fila 2
		f.SetCellValue(sheetName, fmt.Sprintf("A%d", row), product.ProviderNIT)
		f.SetCellValue(sheetName, fmt.Sprintf("B%d", row), product.ProviderName)
		f.SetCellValue(sheetName, fmt.Sprintf("C%d", row), product.InvoiceNumber)
		f.SetCellValue(sheetName, fmt.Sprintf("D%d", row), product.ProductDescription)
		f.SetCellValue(sheetName, fmt.Sprintf("E%d", row), product.Quantity)
		f.SetCellValue(sheetName, fmt.Sprintf("F%d", row), product.UnitPrice)
		f.SetCellValue(sheetName, fmt.Sprintf("G%d", row), product.TotalLineAmount)
	}

	// Aplicar formato a las columnas de números
	style, err := f.NewStyle(&excelize.Style{
		NumFmt: 2, // Formato "0.00"
	})
	if err == nil {
		f.SetColStyle(sheetName, "E:G", style)
	}

	f.SetActiveSheet(index)
	// Eliminar la hoja "Sheet1" por defecto
	f.DeleteSheet("Sheet1")

	// Guardar el archivo
	if err := f.SaveAs(outputPath); err != nil {
		return fmt.Errorf("no se pudo guardar el archivo Excel: %w", err)
	}

	return nil
}
