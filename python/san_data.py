import pandas as pd

# Cargar el archivo
df = pd.read_excel("reporte_productos.xlsx", sheet_name="Productos")

# Seleccionar columnas relevantes para POS
relevant_cols = [
    "Código Producto",
    "Descripción Producto",
    "Cantidad",
    "Precio Unitario",
    "Precio Total Línea",
]

df_clean = df[relevant_cols].copy()

# Renombrar para alinear con GORM
df_clean.rename(
    columns={
        "Código Producto": "codigo",
        "Descripción Producto": "nombre",
        "Cantidad": "cantidad",
        "Precio Unitario": "precio_unitario",
        "Precio Total Línea": "precio_total",
    },
    inplace=True,
)

# Limpiar nulos y duplicados
df_clean = df_clean.dropna(subset=["codigo"])
df_clean = df_clean.drop_duplicates(subset=["codigo"])

# Guardar depurado
df_clean.to_excel("reporte_productos_depurado.xlsx", index=False)
print("Archivo depurado generado: reporte_productos_depurado.xlsx")
