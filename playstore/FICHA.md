# Ficha de Yomikaze para Google Play

**Archivo a subir:** `yomikaze-play-1.11.1.aab` (variante «play», applicationId `app.yomikaze`, minSdk 26, targetSdk 35).
Firmado con la clave de siempre: úsala como *clave de subida* y activa **Play App Signing**.
La clave está en `/root/backups/megumikun.jks` (copia automática diaria en `/root/backups/auto/`). Si la pierdes no podrás actualizar.

## Textos
- **Nombre:** Yomikaze
- **Descripción corta (80):** Tu biblioteca de manga: lee, descarga y recibe avisos de capítulos nuevos.
- **Descripción larga:** Yomikaze es el cliente de tu propio servidor de manga. Lector vertical y por páginas con zoom, descargas al teléfono para leer sin conexión, recomendaciones por género, avisos de capítulos nuevos y descargas inteligentes. Necesitas la dirección de un servidor Yomikaze (autoalojado) y una cuenta.
- **Categoría:** Cómics · **Etiquetas:** manga, lector
- **Política de privacidad (URL obligatoria):** https://mg.servitechrd.us/privacy

## Recursos gráficos que debes preparar
- Icono 512×512 PNG (el de `web/public/icons/yk-icon-512.png` si existe)
- Gráfico de funciones 1024×500
- Mínimo 2 capturas de teléfono (las sacas de la app)

## Formularios de la consola
- **Seguridad de los datos:** recopila nombre de usuario y correo (cuenta), historial de lectura; se envían cifrados (HTTPS) a tu servidor; se pueden eliminar. No hay anuncios ni terceros.
- **Clasificación de contenido:** responde el cuestionario (hay fuentes con contenido +18 opcional: declara «contenido generado por usuarios/fuentes externas»).
- **Cuenta de prueba para la revisión:** crea un usuario de prueba y su contraseña, y la dirección del servidor.
- **Cuenta de desarrollador:** 25 USD (pago único). Las cuentas personales nuevas requieren una prueba cerrada con 12 testers durante 14 días antes de publicar en producción.

## Riesgo que debes conocer
Google rechaza apps que facilitan leer obras con derechos de autor sin permiso. Yomikaze trae fuentes de terceros: si la revisión lo considera infracción, la rechazará o la retirará. Lo más seguro es publicar en Play una versión que solo se conecte a tu servidor y a contenido propio/licenciado, o seguir distribuyendo el APK directo.
