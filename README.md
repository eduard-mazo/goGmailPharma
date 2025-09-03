# GoPharma - Procesador de Facturas desde Gmail

GoPharma es una herramienta de línea de comandos (CLI) desarrollada en Go para automatizar la gestión de facturas electrónicas recibidas en una cuenta de Gmail. La aplicación se conecta de forma segura a la API de Gmail, filtra los correos que contienen facturas según un patrón en el asunto, descarga los archivos adjuntos (XML dentro de un ZIP) y, finalmente, procesa estos XML para extraer los detalles de los productos y consolidarlos en un único archivo de Excel.

## ✨ Características

- **Análisis Inteligente:** Escanea la bandeja de entrada de Gmail y filtra los correos de facturas basándose en un patrón de asunto personalizable (`NIT;Razón Social;N° Factura;Consecutivo;Nombre Comercial`).
- **Procesamiento Concurrente:** Realiza la obtención de metadatos y la descarga de adjuntos de forma concurrente, optimizando el tiempo de ejecución.
- **Mecanismo de Reintentos:** Si alguna operación (obtención de metadatos o descarga) falla, guarda un registro en archivos `.csv` de pendientes (`metadata_pendientes.csv`, `descargas_pendientes.csv`) para poder reintentarla más tarde sin tener que volver a procesar todo.
- **Extracción de Datos:** Parsea los archivos XML de las facturas (formato DIAN UBL 2.1) para extraer información detallada de cada producto o servicio facturado.
- **Reporte Consolidado:** Genera un único archivo de Excel (`reporte_productos.xlsx`) con todos los productos de todas las facturas descargadas, ideal para análisis y contabilidad.
- **Autenticación Segura:** Utiliza el protocolo OAuth 2.0 para un acceso seguro a la API de Gmail, manteniendo tus credenciales protegidas.

---

## 🚀 Puesta en Marcha

### Prerrequisitos

1.  **Go:** Tener instalado Go en tu sistema (versión 1.18 o superior).
2.  **Cuenta de Google:** Una cuenta de Gmail a la que se analizarán los correos.
3.  **Proyecto en Google Cloud Platform:**
    - Crea un nuevo proyecto en la [Consola de Google Cloud](https://console.cloud.google.com/).
    - Habilita la **API de Gmail** para tu proyecto.
    - Crea credenciales para una **"Aplicación de escritorio"** en la sección "Credenciales" de la API.
    - Descarga el archivo JSON con las credenciales y renómbralo a `credentials.json`. Colócalo en la raíz de este proyecto.

### Instalación

1.  **Clona el repositorio:**

    ```sh
    git clone https://github.com/eduard-mazo/goGmailPharma
    cd goPharma
    ```

2.  **Instala las dependencias:**
    El proyecto utiliza módulos de Go, por lo que las dependencias se descargarán automáticamente al construir o ejecutar. Las dependencias clave son:

    - `google.golang.org/api` para la API de Gmail.
    - `golang.org/x/oauth2` para la autenticación.
    - `github.com/spf13/cobra` para la interfaz de línea de comandos.
    - `github.com/xuri/excelize/v2` para la generación de archivos Excel.

3.  **Construye el ejecutable:**
    ```sh
    go build -o goPharma
    ```
    Esto creará un archivo ejecutable llamado `goPharma` (o `goPharma.exe` en Windows).

---

## ⚙️ Uso

La primera vez que ejecutes cualquier comando, la aplicación te pedirá que autorices el acceso a tu cuenta de Gmail a través del navegador.

1.  Se mostrará una URL en la terminal. Cópiala y pégala en tu navegador.
2.  Inicia sesión con tu cuenta de Google y concede los permisos solicitados.
3.  Serás redirigido a una página que te mostrará un código de autorización. Cópialo.
4.  Pega el código en la terminal y presiona Enter.

Se creará un archivo `token.json` que guardará tu sesión. No tendrás que repetir este proceso a menos que el token expire o sea revocado.

### Comandos Disponibles

Todos los comandos se ejecutan a través del binario principal. Ejemplo: `./goPharma analyze`.

- **`analyze`**: **Fase 1 - Analizar Asuntos**
  Escanea todos los correos, identifica las facturas por el asunto y guarda sus metadatos en `facturas_filtradas.csv`.

  ```sh
  ./goPharma analyze
  ```

- **`download`**: **Fase 2 - Descargar Adjuntos**
  Lee `facturas_filtradas.csv`, descarga los adjuntos `.zip` de cada correo, extrae el XML y lo guarda en la carpeta `facturas_xml/{NIT_PROVEEDOR}/{NUMERO_FACTURA}.xml`.

  ```sh
  ./goPharma download
  ```

- **`process`**: **Fase 3 - Procesar XML y Generar Excel**
  Lee `facturas_filtradas.csv`, busca los XML correspondientes en la carpeta `facturas_xml`, extrae los detalles de cada producto y los consolida en `reporte_productos.xlsx`.

  ```sh
  ./goPharma process
  ```

- **`retry`**: **Manejo de Errores**
  Este comando tiene subcomandos para reintentar operaciones fallidas.
  - **`retry metadata`**: Reintenta obtener los metadatos de los correos guardados en `metadata_pendientes.csv`.
    ```sh
    ./goPharma retry metadata
    ```
  - **`retry downloads`**: Reintenta descargar los adjuntos de las facturas guardadas en `descargas_pendientes.csv`.
    ```sh
    ./goPharma retry downloads
    ```

---

## 📁 Estructura del Proyecto

- **/main.go**: Punto de entrada de la aplicación y definición de los comandos CLI.
- **/gmailclient**: Módulo encargado de la autenticación y comunicación con la API de Gmail.
- **/analyzer**: Contiene la lógica para filtrar correos, analizar asuntos y manejar los archivos CSV.
- **/processor**: Lógica para procesar una factura individual, incluyendo la descarga, descompresión y el nuevo parseo del XML.
- **/excelgenerator**: Módulo dedicado a crear y escribir los datos consolidados en el archivo Excel.
- **`credentials.json`**: Tus credenciales de la API de Google (debes añadirlo tú).
- **`token.json`**: Token de sesión de OAuth 2.0 (generado automáticamente).
- **`facturas_filtradas.csv`**: Salida del comando `analyze`.
- **`reporte_productos.xlsx`**: Salida del comando `process`.
- **/facturas_xml**: Directorio donde se guardan los XML descargados.
