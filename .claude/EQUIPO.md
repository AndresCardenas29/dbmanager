# Equipo de desarrollo

| Rol | Agente | Modelo | Responsabilidad |
|---|---|---|---|
| Orquestador | sesión principal | Opus | Planifica, define contratos entre backend y frontend, reparte tareas, integra, hace commit y push |
| Explorador | `explorador` | Haiku | Lee el repo y entrega contexto con rutas exactas; nunca edita |
| Backend | `backend` | Sonnet | Go, `internal/*`, servidor MCP, CI |
| Frontend y diseño | `frontend` | Sonnet | React/TypeScript/Tailwind, diseño, navegación, bindings de Wails |
| Tester y revisor | `revisor` | Sonnet | Revisa el diff, ejecuta pruebas y compilación, escribe pruebas que falten |

Definiciones en `.claude/agents/*.md`.

## Flujo
1. El orquestador pide contexto al **explorador**.
2. Define el contrato (métodos Go, tipos JSON, eventos) y lanza **backend** y **frontend** en paralelo,
   cada uno en su zona (`*.go`/`internal`/`.github` frente a `frontend/`).
3. El **revisor** revisa el resultado; los arreglos vuelven a backend o frontend.
4. El orquestador integra, verifica y hace commit.
