# Diagrama C4 · Nivel 3 (componentes)

## Webapp

El panel consulta el historial al montarse. Al reutilizar una entrada, vuelve a ejecutar la búsqueda mediante `runSearch`, el mismo punto que registra una búsqueda confirmada de mensajes o archivos.

```mermaid
---
title: Webapp · Nivel 3 · Componentes
config:
  flowchart:
    rankSpacing: 32
    padding: 10
---
flowchart TB
  accTitle: Mattermost · Nivel 3: componentes de la webapp
  classDef component fill:#d9ebfa,stroke:#5484ac,color:#102c46
  classDef container fill:#2168a8,stroke:#1d4f7a,color:#fff
  classDef person fill:#08427b,stroke:#052e56,color:#fff

  member["<b>Miembro del equipo</b><br/>[Persona]"]:::person

  subgraph web [" "]
    ui["<b>Panel de búsqueda</b><br/>[Componente · React]<br/>Muestra, ejecuta y permite borrar búsquedas"]:::component
    redux["<b>Historial de búsqueda</b><br/>[Componente · Redux]<br/>Gestiona el estado y las operaciones del historial"]:::component
    client["<b>Client4</b><br/>[Componente · TypeScript]<br/>Cliente de la API REST"]:::component
    ws["<b>Manejador de WebSocket</b><br/>[Componente · TypeScript]<br/>Procesa save y delete"]:::component

    ui -->|"Despacha acciones y lee el estado"| redux
    redux -->|"Consulta, guarda y elimina"| client
    ws -->|"Despacha la actualización recibida"| redux
  end

  server["<b>Servidor Mattermost</b><br/>[Contenedor · Go]"]:::container
  member -->|"Busca, reutiliza y elimina entradas"| ui
  client -->|"Usa la API de historial [HTTPS · REST/JSON]"| server
  server -.->|"Notifica cambios del historial [WebSocket]"| ws
  style web fill:#f4f8fc,stroke:#7894af
```

| Componente | Implementación |
|---|---|
| Panel de búsqueda | `runSearch` registra las búsquedas con términos. `RecentSearches` consulta y muestra el historial, reutiliza una entrada y vuelve a consultar si falla el borrado. [Coordinador](../../webapp/channels/src/components/new_search/new_search.tsx) · [Panel de historial](../../webapp/channels/src/components/new_search/recent_searches.tsx) |
| Historial de búsqueda | Las acciones llaman a `Client4` y actualizan Redux con la respuesta. El reductor elimina duplicados al incorporar una entrada, ordena por `update_at` y conserva hasta cinco. [Acciones](../../webapp/channels/src/packages/mattermost-redux/src/actions/search.ts) · [Reductor](../../webapp/channels/src/packages/mattermost-redux/src/reducers/entities/search.ts) · [Selectores](../../webapp/channels/src/packages/mattermost-redux/src/selectors/entities/search.ts) |
| Client4 | Implementa `getRecentSearches`, `saveRecentSearch` y `deleteRecentSearch`. [Cliente REST](../../webapp/platform/client/src/client4.ts) |
| Manejador de WebSocket | `handleRecentSearchUpdatedEvent` despacha el alta o el borrado al mismo estado Redux que consume el panel. [Manejador](../../webapp/channels/src/actions/websocket_actions.ts) |

## Servidor Mattermost

API4 comprueba que la sesión pertenezca al dueño del historial. La lógica de aplicación delega la persistencia y publica el evento solo cuando el guardado o el borrado tiene éxito.

```mermaid
---
title: Servidor Mattermost · Nivel 3 · Componentes
config:
  flowchart:
    rankSpacing: 32
    padding: 10
---
flowchart TB
  accTitle: Mattermost · Nivel 3: componentes del servidor
  classDef component fill:#d9ebfa,stroke:#5484ac,color:#102c46
  classDef container fill:#2168a8,stroke:#1d4f7a,color:#fff

  client["<b>Webapp</b><br/>[Contenedor · React, Redux, TypeScript]"]:::container

  subgraph server [" "]
    api["<b>API4</b><br/>[Componente · Go / HTTP]<br/>Exige sesión y comprueba el dueño"]:::component
    app["<b>Lógica de búsquedas recientes</b><br/>[Componente · Go]<br/>Valida el guardado y coordina persistencia y eventos"]:::component
    persistence["<b>Persistencia del historial</b><br/>[Componente · Go / SQL]<br/>Implementa RecentSearchStore"]:::component
    hub["<b>Hub WebSocket</b><br/>[Componente · Go]<br/>Distribuye el evento a las sesiones del dueño"]:::component

    api -->|"Delega listar, guardar y borrar [Go]"| app
    app -->|"Invoca RecentSearchStore [Go]"| persistence
    app -.->|"Publica save o delete [Go]"| hub
  end

  db[("<b>Base de datos</b><br/>[Contenedor · PostgreSQL]")]:::container
  client -->|"Consulta, guarda y elimina [HTTPS · REST/JSON]"| api
  hub -.->|"Envía recent_search_updated [WebSocket]"| client
  persistence -->|"Lee y escribe recentsearchqueries [SQL]"| db
  style server fill:#f4f8fc,stroke:#7894af
```

| Componente | Implementación |
|---|---|
| API4 | `InitRecentSearch` registra las rutas con sesión obligatoria. `requireRecentSearchOwner` verifica el dueño antes de delegar. [Rutas y handlers](../../server/channels/api4/recent_search.go) |
| Lógica de búsquedas recientes | `App` fija el usuario, genera la identidad y las marcas de tiempo para el guardado y valida el modelo. Después de un guardado o borrado exitoso, publica el evento con el ID del dueño. [Lógica de aplicación](../../server/channels/app/recent_search.go) · [Modelo](../../server/public/model/recent_search.go) |
| Persistencia del historial | `RecentSearchStore` define `Save`, `GetByUser` y `Delete`. En la composición habitual, `TimerLayer` mide las llamadas y `RetryLayer` las envuelve antes de llegar a `SqlRecentSearchStore`. [Contrato](../../server/channels/store/store.go) · [Composición](../../server/channels/app/platform/service.go) · [Implementación SQL](../../server/channels/store/sqlstore/recent_search_store.go) |
| Hub WebSocket | `PlatformService` dirige el evento al hub del usuario indicado en la difusión. [Publicación](../../server/channels/app/platform/cluster.go) |

[Nivel 2 · Contenedores](c4-container.md) · [Nivel 4 · Código](c4-code.md) · [Índice C4](../../README.md#diagrama-de-arquitectura-c4)
