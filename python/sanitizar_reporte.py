import pandas as pd
import os
import sys


def sanitizar_reporte_productos(
    input_path="reporte_productos.xlsx",
    output_path="datos_depurados.xlsx",
):
    print(f"⏳ Iniciando la limpieza y normalización del archivo '{input_path}'...")

    if not os.path.exists(input_path):
        print(f"❌ ERROR: El archivo de entrada '{input_path}' no fue encontrado.")
        sys.exit(1)

    columnas_necesarias = {
        "NIT Proveedor": str,
        "Razón Social": str,
        "N° Factura": str,
        "Código Producto": str,
        "Descripción Producto": str,
        "Cantidad": float,
        "Precio Unitario": float,
    }

    # --- LECTURA ROBUSTA ---
    try:
        df = pd.read_excel(
            input_path,
            usecols=columnas_necesarias.keys(),
            dtype=columnas_necesarias,
        )
        print("✅ Archivo Excel leído correctamente.")
    except Exception as e:
        print(f"❌ CRÍTICO: No se pudo leer '{input_path}' como Excel. Error: {e}")
        sys.exit(1)

    # --- LIMPIEZA ---
    df.rename(
        columns={
            "NIT Proveedor": "nit_proveedor",
            "Razón Social": "razon_social",
            "N° Factura": "numero_factura",
            "Código Producto": "codigo_producto",
            "Descripción Producto": "nombre_producto",
            "Cantidad": "cantidad",
            "Precio Unitario": "precio_unitario",
        },
        inplace=True,
    )

    for col in [
        "nit_proveedor",
        "razon_social",
        "numero_factura",
        "codigo_producto",
        "nombre_producto",
    ]:
        df[col] = df[col].astype(str).str.strip().str.upper()

    df["cantidad"] = pd.to_numeric(df["cantidad"], errors="coerce").fillna(0)
    df["precio_unitario"] = pd.to_numeric(
        df["precio_unitario"], errors="coerce"
    ).fillna(0)

    filas_originales = len(df)
    df.dropna(
        subset=["nit_proveedor", "numero_factura", "codigo_producto"], inplace=True
    )
    filas_finales = len(df)
    if filas_originales > filas_finales:
        print(f"ℹ️ Se eliminaron {filas_originales - filas_finales} filas inválidas.")

    # --- NORMALIZACIÓN ---
    proveedores_df = (
        df[["nit_proveedor", "razon_social"]].drop_duplicates().reset_index(drop=True)
    )
    productos_df = (
        df[["codigo_producto", "nombre_producto"]]
        .drop_duplicates()
        .reset_index(drop=True)
    )
    facturas_detalle_df = df[
        [
            "nit_proveedor",
            "numero_factura",
            "codigo_producto",
            "cantidad",
            "precio_unitario",
        ]
    ]

    # --- EXPORTACIÓN ---
    try:
        with pd.ExcelWriter(output_path, engine="openpyxl") as writer:
            proveedores_df.to_excel(writer, sheet_name="proveedores", index=False)
            productos_df.to_excel(writer, sheet_name="productos", index=False)
            facturas_detalle_df.to_excel(
                writer, sheet_name="facturas_detalle", index=False
            )
        print(f"✅ Archivo depurado guardado en '{output_path}'.")
        print(
            f"📊 Resumen: {len(proveedores_df)} proveedores | {len(productos_df)} productos | {len(facturas_detalle_df)} líneas de factura."
        )
    except Exception as e:
        print(f"❌ ERROR: No se pudo guardar el archivo Excel. Error: {e}")
        sys.exit(1)


if __name__ == "__main__":
    sanitizar_reporte_productos(input_path="reporte_productos.xlsx")
