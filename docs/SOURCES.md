# Añadir fuentes con un archivo JSON

Cualquier sitio de manga que muestre sus listas y lectores como **HTML normal** se puede añadir sin programar.
Crea un archivo `.json` en la carpeta de fuentes (`MANGAKU_SOURCES`, en el instalador `/etc/mangaku/sources`) y reinicia:

```bash
sudo systemctl restart mangaku        # el log indica: loaded source id=...
```

Los archivos cuyo nombre empiece por `_` o contenga `.example` se ignoran (así puedes dejar plantillas).

## Formato

Un selector se escribe `"selector css@atributo"`. Sin `@atributo` se usa el texto del elemento.
Se pueden dar varios atributos alternativos con `|`: `"img@data-src|src"`.
Las URL aceptan `{page}`, `{query}` (ya codificada) y `{ref}`. Los enlaces relativos se resuelven solos.

```json
{
  "id": "misitio",
  "name": "Mi Sitio",
  "lang": "es",
  "baseUrl": "https://ejemplo.com",
  "adult": false,
  "rateMs": 600,
  "headers": { "Referer": "https://ejemplo.com/" },

  "popular": { "url": "/populares?page={page}", "item": "div.card", "title": "a.titulo", "link": "a.titulo@href", "cover": "img@data-src|src", "next": "a.siguiente" },
  "latest":  { "url": "/recientes?page={page}", "item": "div.card", "title": "a.titulo", "link": "a.titulo@href", "cover": "img@src" },
  "search":  { "url": "/buscar?q={query}&page={page}", "item": "div.card", "title": "a.titulo", "link": "a.titulo@href", "cover": "img@src" },

  "details": {
    "title": "h1", "cover": "div.portada img@src", "description": "div.sinopsis",
    "author": "span.autor", "status": "span.estado", "genres": "div.generos a"
  },
  "chapters": {
    "item": "ul.capitulos li", "title": "a", "link": "a@href",
    "date": "span.fecha", "dateFormat": "02/01/2006", "numberRegex": "(\\d+(?:\\.\\d+)?)"
  },
  "pages": { "item": "div.lector img", "attr": "data-src|src" }
}
```

| Campo | Significado |
|---|---|
| `id` | Identificador único (`a-z`, `0-9`, `-`, `_`). No puede ser `local` ni `mangadex`. |
| `adult` | `true` si **todo** el sitio es +18: irá siempre a la zona +18 y se oculta si está desactivada. |
| `rateMs` | Pausa mínima entre peticiones (por defecto 500 ms). Sé amable con el sitio. |
| `popular` / `latest` / `search` | Opcionales. Sin `search` no se podrá buscar ni usar el cambio automático de fuente *hacia* este sitio. |
| `item` | Selector de cada tarjeta de la lista. `title`, `link` y `cover` son relativos a ella. |
| `next` | Selector que existe solo si hay página siguiente. Sin él se asume que hay más mientras la página traiga resultados. |
| `chapters.url` | Opcional: si la lista de capítulos está en otra URL, p. ej. `"{ref}/capitulos"`. |
| `chapters.numberRegex` | Extrae el número del título/URL. Por defecto, el último número. |
| `pages.url` | Opcional: URL alternativa del lector (por defecto, el enlace del capítulo). |

Mangaku envía `Referer: baseUrl` al pedir imágenes, que es lo que exigen la mayoría de sitios; añade más en `headers` si hace falta.

## Cómo averiguar los selectores

1. Abre el sitio en el navegador → clic derecho sobre un elemento → **Inspeccionar**.
2. En la consola del navegador prueba `document.querySelectorAll("div.card").length` hasta que devuelva lo esperado.
3. Las imágenes con carga diferida suelen usar `data-src` o `data-lazy-src`; ponlos antes que `src`.

## Limitaciones

- Solo HTML estático: sitios que cargan todo con JavaScript (SPA) o con protección anti-bot/Cloudflare no funcionarán con este método.
- Si un sitio cambia su diseño, ajusta los selectores del JSON.
- Revisa los términos del sitio y la legalidad de su contenido en tu país antes de usarlo.
