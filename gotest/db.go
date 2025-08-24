package main

import (
	"fmt"
	"log"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	// cambiar a modernc
	_ "modernc.org/sqlite"
)

// --- ESTRUCTURAS DE LA BASE DE DATOS ---
type Vendedor struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	CreatedAt  time.Time      `json:"created_at" wails:"ts.type=string"`
	UpdatedAt  time.Time      `json:"updated_at" wails:"ts.type=string"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
	Nombre     string         `json:"Nombre"`
	Apellido   string         `json:"Apellido"`
	Cedula     string         `gorm:"unique" json:"Cedula"`
	Email      string         `gorm:"unique" json:"Email"`
	Contrasena string         `json:"Contrasena"`
}

type Cliente struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time      `json:"created_at" wails:"ts.type=string"`
	UpdatedAt time.Time      `json:"updated_at" wails:"ts.type=string"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
	Nombre    string         `json:"Nombre"`
	Apellido  string         `json:"Apellido"`
	TipoID    string         `json:"TipoID"`
	NumeroID  string         `gorm:"unique" json:"NumeroID"`
	Telefono  string         `json:"Telefono"`
	Email     string         `json:"Email"`
	Direccion string         `json:"Direccion"`
}

type Producto struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	CreatedAt   time.Time      `json:"created_at" wails:"ts.type=string"`
	UpdatedAt   time.Time      `json:"updated_at" wails:"ts.type=string"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	Nombre      string         `json:"Nombre"`
	Codigo      string         `gorm:"unique" json:"Codigo"`
	PrecioVenta float64        `json:"PrecioVenta"`
	Stock       int            `json:"Stock"`
}

type Factura struct {
	ID            uint             `gorm:"primaryKey" json:"id"`
	CreatedAt     time.Time        `json:"created_at" wails:"ts.type=string"`
	UpdatedAt     time.Time        `json:"updated_at" wails:"ts.type=string"`
	DeletedAt     gorm.DeletedAt   `gorm:"index" json:"-"`
	NumeroFactura string           `gorm:"unique" json:"NumeroFactura"`
	FechaEmision  time.Time        `json:"fecha_emision" wails:"ts.type=string"`
	VendedorID    uint             `json:"VendedorID"`
	Vendedor      Vendedor         `gorm:"foreignKey:VendedorID" json:"Vendedor"`
	ClienteID     uint             `json:"ClienteID"`
	Cliente       Cliente          `gorm:"foreignKey:ClienteID" json:"Cliente"`
	Subtotal      float64          `json:"Subtotal"`
	IVA           float64          `json:"IVA"`
	Total         float64          `json:"Total"`
	Estado        string           `json:"Estado"`
	MetodoPago    string           `json:"MetodoPago"`
	Detalles      []DetalleFactura `gorm:"foreignKey:FacturaID" json:"Detalles"`
}

type DetalleFactura struct {
	ID             uint           `gorm:"primaryKey" json:"id"`
	CreatedAt      time.Time      `json:"created_at" wails:"ts.type=string"`
	UpdatedAt      time.Time      `json:"updated_at" wails:"ts.type=string"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
	FacturaID      uint           `json:"FacturaID"`
	ProductoID     uint           `json:"ProductoID"`
	Producto       Producto       `json:"Producto"`
	Cantidad       int            `json:"Cantidad"`
	PrecioUnitario float64        `json:"PrecioUnitario"`
	PrecioTotal    float64        `json:"PrecioTotal"`
}

func main() {
	// Conectar usando modernc.org/sqlite (100% Go)
	db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: "file:farmacia.db"}, &gorm.Config{})
	if err != nil {
		log.Fatalf("Error conectando a la base de datos: %v", err)
	}

	// Migrar esquema de Producto
	if err := db.AutoMigrate(&Vendedor{}, &Cliente{}, &Producto{}, &Factura{}, &DetalleFactura{}); err != nil {
		log.Fatalf("Error en migración de base de datos: %v", err)
	}

	admin := Vendedor{
		Nombre:     "admin",
		Apellido:   "admin",
		Cedula:     "1020430991",
		Email:      "admin@farmacia.com",
		Contrasena: "admin",
	}

	if err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "email"}}, // conflicto si ya existe ese email
		DoNothing: true,                             // ignora si ya existe
	}).Create(&admin).Error; err != nil {
		log.Fatalf("❌ Error insertando admin: %v", err)
	}

	fmt.Println("✅ Usuario admin insertado o ya existía")

	// Abrir Excel depurado
	f, err := excelize.OpenFile("reporte_productos_depurado.xlsx")
	if err != nil {
		log.Fatalf("Error abriendo Excel: %v", err)
	}

	rows, err := f.GetRows("Sheet1")
	if err != nil {
		log.Fatalf("Error leyendo filas de Excel: %v", err)
	}

	// Recorrer filas (saltando encabezado)
	for i, row := range rows {
		if i == 0 {
			continue // saltar encabezados
		}
		if len(row) < 5 {
			continue // validar columnas
		}

		producto := Producto{
			Codigo: row[0],
			Nombre: row[1],
		}

		// Parsear cantidad y precios
		if _, err := fmt.Sscanf(row[2], "%d", &producto.Stock); err != nil {
			log.Printf("⚠️ Error parseando Stock en fila %d: %v", i+1, err)
			continue
		}
		if _, err := fmt.Sscanf(row[3], "%f", &producto.PrecioVenta); err != nil {
			log.Printf("⚠️ Error parseando PrecioVenta en fila %d: %v", i+1, err)
			continue
		}

		// Insertar o actualizar según código
		if err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "codigo"}},
			DoUpdates: clause.AssignmentColumns([]string{"nombre", "precio_venta", "stock", "updated_at"}),
		}).Create(&producto).Error; err != nil {
			log.Printf("⚠️ Error insertando producto %s: %v", producto.Codigo, err)
		}
	}

	fmt.Println("✅ Productos cargados correctamente en la base de datos (farmacia.db).")
}
