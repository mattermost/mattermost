# Diagrama C4 · Nivel 4 (código)

Esta vista amplía el componente de persistencia del historial. Muestra cómo `SqlRecentSearchStore` implementa el contrato Go, convierte las filas al modelo y opera sobre `recentsearchqueries`.

```mermaid
---
title: Mattermost · Nivel 4 · Persistencia del historial
config:
  theme: base
  themeVariables:
    primaryColor: '#d9ebfa'
    primaryBorderColor: '#5484ac'
    primaryTextColor: '#102c46'
---
classDiagram
  accTitle: Mattermost · Nivel 4: persistencia de búsquedas recientes
  direction TB

  class RecentSearchStore {
    <<interface>>
    +Save(search)
    +GetByUser(userID, limit)
    +Delete(userID, id)
  }

  class SqlRecentSearchStore {
    <<Go struct>>
    +*SqlStore
  }

  class recentSearchRow {
    <<Go struct>>
    toModel() *RecentSearch
  }

  class RecentSearch {
    <<Go model>>
    +string Id
    +string UserId
    +string Terms
    +string SearchType
    +string TeamId
    +int64 CreateAt
    +int64 UpdateAt
  }

  class recentsearchqueries {
    <<PostgreSQL table>>
    id PK
    userid
    terms
    searchtype
    teamid
    createat
    updateat
  }

  RecentSearchStore <|.. SqlRecentSearchStore : implementa
  SqlRecentSearchStore ..> recentSearchRow : mapea filas
  SqlRecentSearchStore ..> recentsearchqueries : consulta y modifica
  recentSearchRow ..> RecentSearch : convierte
```

| Operación | Comportamiento |
|---|---|
| `Save` | Inserta una entrada o, si coincide la clave única `(userid, md5(terms), searchtype, teamid)`, actualiza `updateat` y conserva el `id` y `createat` existentes. En la misma transacción conserva las cinco filas más recientes del usuario. |
| `GetByUser` | Filtra por `userid`, ordena por `updateat DESC` y aplica el límite recibido. La lógica de aplicación pasa `RecentSearchLimit` (5). |
| `Delete` | Filtra por `userid` e `id`. Devuelve `ErrNotFound` si no se borró ninguna fila. |

La migración `000233` define la tabla y el índice de lectura `(userid, updateat DESC)`. La `000234` cambia los identificadores a `VARCHAR(26)` y crea el índice único sobre el hash de los términos. [Creación de la tabla](../../server/channels/db/migrations/postgres/000233_create_recent_search_queries.up.sql) · [Ajuste del esquema](../../server/channels/db/migrations/postgres/000234_alter_recent_search_queries_types.up.sql)

[Contrato Go](../../server/channels/store/store.go) · [Implementación SQL](../../server/channels/store/sqlstore/recent_search_store.go) · [Modelo](../../server/public/model/recent_search.go)

[Nivel 3 · Componentes](c4-component.md) · [Índice C4](../../README.md#diagrama-de-arquitectura-c4)
