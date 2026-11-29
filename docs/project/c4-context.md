# Diagrama C4 · Nivel 1 (contexto)

Esta vista sitúa la mejora de búsquedas recientes en Mattermost, el sistema que el miembro del equipo usa para colaborar y buscar mensajes y archivos. El administrador instala y configura la instancia autoalojada.

```mermaid
flowchart TB
  accTitle: Mattermost · Nivel 1: contexto del sistema
  classDef person fill:#08427b,stroke:#052e56,color:#fff
  classDef system fill:#2168a8,stroke:#1d4f7a,color:#fff

  miembro["<b>Miembro del equipo</b><br/>[Persona]"]:::person
  admin["<b>Administrador</b><br/>[Persona]"]:::person
  mattermost["<b>Mattermost</b><br/>[Sistema de software]<br/>Plataforma de colaboración con canales, mensajes y búsqueda"]:::system

  miembro -->|"Colabora en canales y busca mensajes y archivos"| mattermost
  admin -->|"Instala y configura la instancia autoalojada"| mattermost
```

## Elementos

| Elemento | Tipo | Descripción |
|---|---|---|
| Miembro del equipo | Persona | Utiliza Mattermost para comunicarse, participar en canales y consultar información compartida. |
| Administrador | Persona | Instala, administra y configura la instancia de Mattermost del equipo. |
| Mattermost | Sistema de software | Plataforma de comunicación y colaboración que permite organizar conversaciones en canales, intercambiar mensajes, responder en hilos y buscar información. |

## Relaciones

| Origen | Destino | Descripción |
|---|---|---|
| Miembro del equipo | Mattermost | Colabora en canales, busca mensajes y archivos, y puede reutilizar o eliminar entradas de su historial de búsqueda. |
| Administrador | Mattermost | Administra y configura la instancia. |

[Nivel 2 · Contenedores](c4-container.md) · [Índice C4](../../README.md#diagrama-de-arquitectura-c4)
