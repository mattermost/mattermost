# Diagrama C4 · Nivel 2 (contenedores)

La webapp, el servidor Go y PostgreSQL colaboran para que cada miembro consulte, reutilice y elimine sus búsquedas recientes. La vista se limita a los contenedores que participan en la mejora web.

![Nivel 2 de C4: miembro del equipo, webapp, servidor Go y PostgreSQL](c4-container.png)

<details>
<summary>Fuente Mermaid</summary>

```mermaid
---
title: Mattermost · Nivel 2 · Contenedores de búsquedas recientes
config:
  flowchart:
    rankSpacing: 32
    padding: 10
---
flowchart TB
  accTitle: Mattermost · Nivel 2: contenedores de búsquedas recientes
  classDef person fill:#08427b,stroke:#052e56,color:#fff
  classDef container fill:#2168a8,stroke:#1d4f7a,color:#fff

  miembro["<b>Miembro del equipo</b><br/>[Persona]"]:::person

  subgraph mm [" "]
    webapp["<b>Webapp</b><br/>[Contenedor · React y Redux]<br/>Muestra el historial"]:::container
    server["<b>Servidor Mattermost</b><br/>[Contenedor · Go]<br/>Gestiona y sincroniza el historial"]:::container
    db[("<b>Base de datos</b><br/>[Contenedor · PostgreSQL]<br/>Almacena el historial por usuario")]:::container
    webapp -->|"Gestiona el historial [HTTPS · REST/JSON]"| server
    server -.->|"Notifica cambios [WebSocket]"| webapp
    server -->|"Lee y escribe el historial [SQL]"| db
  end

  miembro -->|"Usa el buscador [HTTPS]"| webapp
  style mm fill:#f4f8fc,stroke:#7894af
```

</details>

## Interfaces entre contenedores

| Origen → destino | Interfaz | Uso |
|---|---|---|
| Webapp → servidor | `GET /api/v4/users/{user_id}/recent_searches` | Recupera hasta cinco entradas por orden de uso reciente. |
| Webapp → servidor | `POST /api/v4/users/{user_id}/recent_searches` | Registra o vuelve a poner al inicio una búsqueda de mensajes o archivos. |
| Webapp → servidor | `DELETE /api/v4/users/{user_id}/recent_searches/{search_id}` | Borra una entrada del usuario autenticado. |
| Servidor → webapp | Evento WebSocket `recent_search_updated` | Envía al dueño un `save` con la entrada o un `delete` con su identificador. |
| Servidor → PostgreSQL | SQL | Lee y escribe la tabla `recentsearchqueries`. |

[Nivel 1 · Contexto](c4-context.md) · [Nivel 3 · Componentes](c4-component.md) · [Índice C4](../../README.md#diagrama-de-arquitectura-c4)
