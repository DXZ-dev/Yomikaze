# Mangaku

Servidor de manga **autoalojado**: un único binario, sin dependencias, con lector web moderno
(PWA instalable), varias fuentes, biblioteca por usuario y lectura **sin conexión**.

- **Un solo binario (~13 MB)** con la interfaz incluida. Base de datos SQLite integrada. Sin Java, sin Node, sin Docker obligatorio.
- **Fuentes externas**: MangaDex (API oficial), tu biblioteca local (CBZ/ZIP/carpetas) y **cualquier otra web** mediante un archivo JSON con selectores CSS (sin programar).
- **Dos zonas en la biblioteca: Normal y +18**, separadas. El contenido +18 está oculto hasta que lo activas.
- **Cambio automático de fuente**: si un capítulo no carga, Mangaku busca la misma serie en tus otras fuentes y te ofrece leer *ese mismo capítulo* allí con un clic.
- **Funciona sin internet y sin servidor** (ver [Modo sin conexión](#modo-sin-conexión)).
- Multiusuario con progreso de lectura, historial, capítulos nuevos automáticos, exportación a CBZ.
- Lector paginado (manga, derecha→izquierda) y **webtoon** vertical, atajos de teclado y gestos táctiles.

## Instalación

### Linux / Ubuntu / Debian / Raspberry Pi (recomendado)

Necesita systemd. Instala el binario, crea un usuario de sistema y un servicio endurecido.

```bash
curl -fsSL https://raw.githubusercontent.com/DXZ-dev/Yomikaze/main/install.sh | sudo REPO=DXZ-dev/Yomikaze bash
```

Después abre `http://IP-DEL-SERVIDOR:8080` y crea la cuenta de administrador.
- Actualizar: `curl -fsSL .../install.sh | sudo REPO=DXZ-dev/Yomikaze bash -s -- --update`
- Desinstalar: `sudo bash install.sh --uninstall` (conserva tus datos; añade `--purge` para borrarlos)
- Probar sin cambiar nada: `bash install.sh --dry-run`

Rutas: binario `/usr/local/bin/mangaku` · configuración `/etc/mangaku/mangaku.env` · datos `/var/lib/mangaku` · logs `journalctl -u mangaku -f`.

> Cambia `DXZ-dev/Yomikaze` por tu usuario/repositorio de GitHub. El instalador descarga el binario publicado en *Releases* y verifica su SHA-256.

### Docker

```bash
docker compose up -d        # usa docker-compose.yml (construye la imagen localmente)
```

Volúmenes: `./data` (obligatorio), `./library` (tu manga local, opcional), `./sources` (fuentes JSON, opcional).

### Desde el código fuente

Requiere Go 1.26 o superior.

```bash
make build && ./bin/mangaku         # http://localhost:8080
```

## Primer uso

1. Abre la web y crea el administrador (mínimo 8 caracteres).
2. **Explorar** → elige una fuente → abre un manga → **Añadir a biblioteca**.
3. Pulsa un capítulo para leer. El progreso se guarda solo.
4. En **Ajustes** elige tus idiomas (se aplican a MangaDex) y, si quieres, activa la zona +18.

Para añadir más gente: *Ajustes → Servidor → Añadir usuario*. ¿Olvidaste la contraseña?

```bash
sudo -u mangaku env MANGAKU_DATA=/var/lib/mangaku mangaku passwd TU_USUARIO NUEVA_CLAVE
```

## Zonas Normal y +18

- La biblioteca tiene dos pestañas: **Normal** y **+18**. Nunca se mezclan.
- Cada manga se clasifica según la fuente (MangaDex indica su clasificación). Puedes moverlo a mano desde su ficha.
- Con la opción desactivada (por defecto, y con confirmación de mayoría de edad al activarla) el contenido +18 no aparece en
  Explorar, biblioteca, historial, descargas ni búsquedas, y el servidor lo rechaza aunque alguien pida su URL.
- En tu biblioteca local, las series dentro de una carpeta llamada `adult` (o `+18`, `18+`, `nsfw`) van a la zona +18.
- Cada usuario tiene su propio ajuste.

## Cambio automático de fuente

Si al abrir un capítulo la fuente falla (caída, capítulo eliminado, bloqueo…), el lector abre un panel que **busca la misma serie en las demás fuentes**
(por título) y localiza **el mismo número de capítulo**. Te muestra algo como *"Puedes leer el capítulo 42 en: Mirror Site → Leer aquí"*.
También puedes pulsar **Otras fuentes** en la ficha de cualquier manga. Cuantas más fuentes tengas instaladas, mejores alternativas.

## Modo sin conexión

Hay dos niveles, para dos situaciones distintas:

| Situación | Qué haces | Qué funciona |
|---|---|---|
| El **servidor no tiene internet** (pero tú llegas a él por la red local) | Descarga capítulos con **Servidor** | Se leen desde el disco del servidor; ni siquiera se consulta la fuente. Portadas y fichas también. |
| **No llegas al servidor** (sin wifi, fuera de casa, servidor apagado) | Guarda capítulos con **Dispositivo** | La app (PWA) abre sin red, lista y lee lo guardado, y sincroniza tu progreso cuando vuelve la conexión. |

- Selecciona capítulos en la ficha del manga (o "Descargar no leídos") y elige **Servidor** o **Dispositivo**. Pueden combinarse.
- Las descargas del servidor se hacen en cola, sobreviven a reinicios y se pueden exportar a **CBZ**.
- Las descargas del dispositivo viven en el almacenamiento del navegador; instala la app (menú del navegador → *Instalar*) para que no se limpie.
- Un capítulo no descargado sí necesita su fuente: sin internet mostrará el aviso correspondiente.

## Fuentes

| Fuente | Tipo | Notas |
|---|---|---|
| **MangaDex** | API oficial | Incluida. Muchas series con licencia oficial solo enlazan a la editorial y no tienen páginas legibles; Mangaku las omite y te lo explica. |
| **Biblioteca local** | Archivos | Activa con `MANGAKU_LIBRARY`. Estructura: `Serie/Capítulo 1.cbz` o `Serie/Capítulo 1/001.jpg`. |
| **JSON** | Scraper declarativo | Cualquier web, con selectores CSS. Guía en [docs/SOURCES.md](docs/SOURCES.md). |

Respeta los derechos de autor y los términos de cada sitio. Mangaku es una herramienta: tú eliges qué fuentes añades y eres responsable de su uso.
Las fuentes JSON de sitios concretos pueden dejar de funcionar si el sitio cambia; basta editar el JSON.

## Novedades de uso

- **Idioma y «Todos»**: el selector de la barra superior filtra fuentes y mangas por idioma; en Explorar, «Todos» busca en todas las fuentes a la vez, con filtros de estado, género y zona.
- **Notificaciones**: Mangaku revisa la biblioteca cada `MANGAKU_UPDATE_HOURS` horas y avisa de capítulos nuevos (estados Nuevas / Leídas / Archivadas, acciones masivas y avisos del navegador). Cada serie puede silenciarse o descargar sola.
- **Continuidad**: cada cuenta guarda qué leyó, qué está leyendo y qué leerá (estantes Leyendo, Por leer, Completados, En pausa, Abandonados) con «Continuar leyendo».
- **Lector**: webtoon vertical por defecto, scroll suave, zoom del manga con − / + (teclas `+ − 0`), pellizco y doble toque, modo página a página, ajustes de brillo, filtro cálido y fondo.
- **Fuentes favoritas e iconos**: en Explorar marca ⭐ las fuentes que usas; quedan fijadas junto a «Todos». Cada fuente muestra el icono de su sitio y un punto de color si no responde (el servidor las prueba cada 30 min).
- **Descargas**: solo el administrador guarda capítulos en el servidor. Los demás usuarios los guardan en su dispositivo y, si el capítulo ya está en el servidor, Mangaku les sugiere leerlo de ahí en vez de la fuente. El admin tiene además «descarga inteligente» (baja los siguientes y limpia lo leído).
- **Colecciones y estadísticas**: listas propias (Favoritos, Fin de semana…) y página de estadísticas con rachas y géneros.
- **OPDS**: `http://TU-SERVIDOR:8080/opds` (usuario y contraseña) para apps como Mihon o KOReader.
- **Copias automáticas**: la base de datos se copia cada día en `data/backups` (se conservan 7).
- **Permisos**: tras iniciar sesión el navegador pide, con tu confirmación, avisos, almacenamiento protegido e instalación.
- **Copia de seguridad**: Ajustes → exportar/importar biblioteca y progreso en JSON.

## Puente a Suwayomi (opcional)

Si ya tienes un [Suwayomi-Server](https://github.com/Suwayomi/Suwayomi-Server) con extensiones instaladas, Mangaku puede usar todas sus fuentes:

```bash
MANGAKU_SUWAYOMI=http://127.0.0.1:4567
# si Suwayomi tiene login básico:
MANGAKU_SUWAYOMI_AUTH=usuario:clave
```

- Las fuentes aparecen en **Explorar** agrupadas como «Suwayomi · idioma» y también participan en el cambio automático de fuente.
- Las fuentes marcadas NSFW en Suwayomi se tratan como **+18** y solo se ven con esa zona activada.
- La lista se refresca cada 10 minutos; si Suwayomi cae, Mangaku sigue funcionando (lo descargado se lee igual).
- Al explorar, Suwayomi añade los mangas a su propia base de datos (es el comportamiento de su API).

## Configuración

Variables de entorno (en `/etc/mangaku/mangaku.env` con el instalador) o indicadores `-addr -data -library -sources`:

| Variable | Por defecto | Descripción |
|---|---|---|
| `MANGAKU_ADDR` | `:8080` | Dirección y puerto de escucha |
| `MANGAKU_DATA` | `./data` | Base de datos, descargas y caché |
| `MANGAKU_LIBRARY` | *(vacío)* | Carpeta de manga local |
| `MANGAKU_SOURCES` | `./sources` | Carpeta con fuentes `*.json` |
| `MANGAKU_LANGS` | `en,es` | Idiomas por defecto de usuarios nuevos |
| `MANGAKU_UPDATE_HOURS` | `6` | Búsqueda de capítulos nuevos (0 = desactivada) |
| `MANGAKU_CACHE_MB` | `2048` | Tamaño máximo de la caché de imágenes |
| `MANGAKU_DOWNLOAD_WORKERS` | `2` | Descargas simultáneas |
| `MANGAKU_SECURE_COOKIE` | `0` | `1` si lo publicas tras HTTPS |
| `MANGAKU_SUWAYOMI` | — | URL de un Suwayomi-Server para usar sus fuentes |
| `MANGAKU_SUWAYOMI_AUTH` | — | `usuario:clave` si Suwayomi tiene login básico |

**Copia de seguridad:** copia la carpeta `MANGAKU_DATA` (con el servicio parado o usando `sqlite3 .backup`).

## Acceso desde fuera de casa

Mangaku sirve HTTP. Para internet, ponlo detrás de un proxy inverso con HTTPS (y `MANGAKU_SECURE_COOKIE=1`), por ejemplo con Caddy:

```
manga.tudominio.com {
    reverse_proxy 127.0.0.1:8080
}
```

o a través de una VPN como WireGuard/Tailscale. Seguridad incluida: contraseñas con bcrypt, sesiones con cookie `HttpOnly`/`SameSite`,
protección CSRF, límite de intentos de acceso, cabeceras de seguridad (CSP) y servicio systemd con sandbox.

## Desarrollo

```bash
make test                 # go vet + tests
make build                # bin/mangaku
make release VERSION=v1.0.0   # dist/ con los binarios amd64 y arm64
```

```
cmd/mangaku        punto de entrada (servidor, passwd, healthcheck)
internal/app       lógica: biblioteca, descargas, caché, sincronización, alternativas
internal/source    fuentes: mangadex, local, scraper JSON
internal/server    API HTTP + estáticos
web/public         interfaz (JavaScript sin build) + service worker
```

## Publicar en GitHub

```bash
git init && git add . && git commit -m "Mangaku"
git remote add origin git@github.com:TU_USUARIO/mangaku.git && git push -u origin main
git tag v1.0.0 && git push origin v1.0.0     # GitHub Actions compila y publica la release + imagen Docker
```

Después sustituye `DXZ-dev` por tu usuario en este README, `install.sh`, `docker-compose.yml` y `deploy/mangaku.service`.

## Licencia

MIT
