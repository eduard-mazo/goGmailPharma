// processor/xml_parser.go
package processor

import (
	"encoding/xml"
	"fmt"
	"os"
)

// --- Estructuras para el parseo del XML (formato UBL 2.1 DIAN) ---

// Invoice representa la estructura principal del XML de la factura.
type Invoice struct {
	XMLName      xml.Name      `xml:"Invoice"`
	InvoiceLines []InvoiceLine `xml:"InvoiceLine"`
}

// AttachedDocument se usa cuando la factura está dentro de esta etiqueta.
type AttachedDocument struct {
	XMLName    xml.Name   `xml:"AttachedDocument"`
	Attachment Attachment `xml:"Attachment"`
}

type Attachment struct {
	ExternalReference ExternalReference `xml:"ExternalReference"`
}

type ExternalReference struct {
	Description CData `xml:"Description"`
}

type CData struct {
	Text string `xml:",cdata"`
}

// InvoiceLine representa una línea de producto/servicio en la factura.
type InvoiceLine struct {
	ID                  float64 `xml:"ID"`
	Note                string  `xml:"Note"`
	InvoicedQuantity    float64 `xml:"InvoicedQuantity"`
	LineExtensionAmount float64 `xml:"LineExtensionAmount"`
	Item                Item    `xml:"Item"`
	Price               Price   `xml:"Price"`
}

// Item contiene la descripción, código y propiedades adicionales del producto.
type Item struct {
	Description                string                     `xml:"Description"`
	StandardItemIdentification StandardItemIdentification `xml:"StandardItemIdentification"`
	SellersItemIdentification  SellersItemIdentification  `xml:"SellersItemIdentification"`
	AdditionalItemProperties   []AdditionalItemProperty   `xml:"AdditionalItemProperty"`
}

// StandardItemIdentification contiene el código del producto (ej. EAN, PLU).
type StandardItemIdentification struct {
	ID string `xml:"ID"`
}

// SellersItemIdentification
type SellersItemIdentification struct {
	ID string `xml:"ID"`
}

// AdditionalItemProperty representa un par clave-valor de una propiedad.
type AdditionalItemProperty struct {
	Name  string `xml:"Name"`
	Value string `xml:"Value"`
}

// Price contiene el precio unitario.
type Price struct {
	PriceAmount  float64 `xml:"PriceAmount"`
	BaseQuantity float64 `xml:"BaseQuantity"`
}

// ParsedProduct es la estructura limpia que devolverá la función de parseo.
type ParsedProduct struct {
	Description string
	Code        string
	Quantity    float64
	UnitPrice   float64
	Total       float64
	Properties  map[string]string // Propiedades adicionales (Name -> Value)
}

// ParseInvoiceXML lee un archivo XML y extrae los detalles de los productos.
func ParseInvoiceXML(xmlPath string) ([]ParsedProduct, error) {
	xmlFile, err := os.Open(xmlPath)
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir el archivo XML '%s': %w", xmlPath, err)
	}
	defer xmlFile.Close()

	byteValue, err := os.ReadFile(xmlPath)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el contenido del archivo XML: %w", err)
	}

	var invoice Invoice
	xml.Unmarshal(byteValue, &invoice)

	if len(invoice.InvoiceLines) == 0 {
		var attachedDoc AttachedDocument
		if err := xml.Unmarshal(byteValue, &attachedDoc); err != nil {
			return nil, fmt.Errorf("el archivo no parece ser una factura DIAN válida (error de unmarshal): %w", err)
		}
		if err := xml.Unmarshal([]byte(attachedDoc.Attachment.ExternalReference.Description.Text), &invoice); err != nil {
			return nil, fmt.Errorf("no se pudo decodificar el CDATA de la factura: %w", err)
		}
	}

	if len(invoice.InvoiceLines) == 0 {
		return nil, fmt.Errorf("no se encontraron líneas de factura (<InvoiceLine>) en el archivo '%s'", xmlPath)
	}

	var products []ParsedProduct
	for _, line := range invoice.InvoiceLines {
		// Convertir las propiedades adicionales a un mapa
		props := make(map[string]string)
		for _, prop := range line.Item.AdditionalItemProperties {
			props[prop.Name] = prop.Value
		}

		products = append(products, ParsedProduct{
			Description: line.Item.Description,
			Code:        line.Item.StandardItemIdentification.ID,
			Quantity:    line.InvoicedQuantity,
			UnitPrice:   line.Price.PriceAmount,
			Total:       line.LineExtensionAmount,
			Properties:  props,
		})
	}

	return products, nil
}
