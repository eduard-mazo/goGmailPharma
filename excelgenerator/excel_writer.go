// excelgenerator/excel_writer.go
package excelgenerator

import (
	"fmt"
	"sort"

	"github.com/xuri/excelize/v2"
)

// ProductData es la estructura de datos consolidada para escribir en el Excel.
type ProductData struct {
	ProviderNIT        string
	ProviderName       string
	InvoiceNumber      string
	ProductCode        string // Nuevo campo
	ProductDescription string
	Quantity           float64
	UnitPrice          float64
	TotalLineAmount    float64
	Properties         map[string]string // Nuevo: propiedades dinámicas
}

// CreateProductExcel crea un archivo Excel a partir de una lista de productos con columnas dinámicas.
func CreateProductExcel(data []ProductData, outputPath string) error {
	f := excelize.NewFile()
	defer f.Close()

	sheetName := "Productos"
	index, err := f.NewSheet(sheetName)
	if err != nil {
		return fmt.Errorf("no se pudo crear la hoja de cálculo: %w", err)
	}

	// --- Lógica para Cabeceras Dinámicas ---

	// 1. Definir cabeceras estáticas
	staticHeaders := []string{
		"NIT Proveedor", "Razón Social", "N° Factura", "Código Producto",
		"Descripción Producto", "Cantidad", "Precio Unitario", "Precio Total Línea",
	}

	// 2. Recopilar todas las claves de propiedades únicas de todos los productos
	propertyKeysSet := make(map[string]struct{})
	for _, product := range data {
		for key := range product.Properties {
			propertyKeysSet[key] = struct{}{}
		}
	}

	// 3. Crear una lista ordenada de las claves dinámicas para un orden consistente
	dynamicHeaders := make([]string, 0, len(propertyKeysSet))
	for key := range propertyKeysSet {
		dynamicHeaders = append(dynamicHeaders, key)
	}
	sort.Strings(dynamicHeaders) // Ordenar alfabéticamente

	// 4. Combinar cabeceras estáticas y dinámicas
	allHeaders := append(staticHeaders, dynamicHeaders...)

	// Escribir la fila de cabecera en el Excel
	for i, header := range allHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheetName, cell, header)
	}

	// --- Escribir los datos de los productos ---
	for i, product := range data {
		row := i + 2 // Empezar desde la fila 2

		// Escribir datos estáticos
		f.SetCellValue(sheetName, fmt.Sprintf("A%d", row), product.ProviderNIT)
		f.SetCellValue(sheetName, fmt.Sprintf("B%d", row), product.ProviderName)
		f.SetCellValue(sheetName, fmt.Sprintf("C%d", row), product.InvoiceNumber)
		f.SetCellValue(sheetName, fmt.Sprintf("D%d", row), product.ProductCode)
		f.SetCellValue(sheetName, fmt.Sprintf("E%d", row), product.ProductDescription)
		f.SetCellValue(sheetName, fmt.Sprintf("F%d", row), product.Quantity)
		f.SetCellValue(sheetName, fmt.Sprintf("G%d", row), product.UnitPrice)
		f.SetCellValue(sheetName, fmt.Sprintf("H%d", row), product.TotalLineAmount)

		// Escribir datos dinámicos
		// Itera sobre la lista ordenada de cabeceras dinámicas para mantener el orden de las columnas
		for j, headerKey := range dynamicHeaders {
			colIndex := len(staticHeaders) + j + 1
			cell, _ := excelize.CoordinatesToCellName(colIndex, row)

			// Si el producto actual tiene esta propiedad, escribe su valor. Si no, deja la celda en blanco.
			if value, ok := product.Properties[headerKey]; ok {
				f.SetCellValue(sheetName, cell, value)
			}
		}
	}

	// Aplicar formato a las columnas de números
	style, err := f.NewStyle(&excelize.Style{
		NumFmt: 2, // Formato "0.00"
	})
	if err == nil {
		// Columnas F, G y H son Cantidad, Precio Unitario y Total
		f.SetColStyle(sheetName, "F:H", style)
	}

	f.SetActiveSheet(index)
	f.DeleteSheet("Sheet1")

	if err := f.SaveAs(outputPath); err != nil {
		return fmt.Errorf("no se pudo guardar el archivo Excel: %w", err)
	}

	return nil
}
