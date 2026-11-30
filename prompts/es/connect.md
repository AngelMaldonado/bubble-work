Configura Bubble Work **solo en este asistente**. Usa el formato real de configuración de tu cliente; pregunta si no puedes identificarlo. No configures otro cliente.

Transporte: HTTP transmisible (Streamable HTTP)
URL: {{url}}
Authorization: Bearer {{token}}
X-Bubble-Connect: {{version}}

La segunda cabecera permite ver las versiones de configuración en **Ajustes → Tokens**. Si el cliente admite una sola cabecera, usa Authorization. Guarda el token en el gestor de credenciales o en la configuración del cliente; no lo repitas ni lo añadas a las instrucciones del proyecto. Lista las herramientas para confirmar la conexión: `agents_md` debe estar disponible en todos los perfiles. Si falla, informa del error exacto.

Pregunta antes de añadir o reemplazar esta sección en las instrucciones del proyecto. Conserva el resto del archivo. Sustituye `<SLUG>` por el slug del proyecto; usa `project_list` o pregunta si no está claro.

```markdown
## Bubble Work

Versión de esta sección: `bubble-work connect {{version}}`.

El trabajo de este repositorio se lleva en Bubble Work por MCP. Proyecto: `<SLUG>`.
```

Para actualizar una configuración anterior, usa el prompt vigente en **Ajustes → Tokens** con el token existente.
