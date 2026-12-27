# Kit de la plataforma


Lee docs/PLATAFORMA.md, docs/ARQUITECTURA-PLATAFORMA.md, docs/FASES-PLATAFORMA.md y docs/diseno/DISENO.md, y
mira las imágenes de docs/diseno/. Propón los cambios a CLAUDE.md
sin borrar reglas existentes: agrega esos documentos a la lista de lectura y
estas reglas.
- Los límites de cada lugar los aplica el servidor.
- Una conversación solo la leen sus participantes; lo garantiza la base de datos.
- La plataforma no recibe, guarda ni transfiere el dinero de los clientes de un lugar.
- Ninguna ciudad tiene código propio.
- El menú digital es un módulo del mismo backend, y sus pruebas siguen en verde.
- Nada se publica en internet sin login ni con modos de desarrollo activos.
Muéstrame el cambio antes de guardarlo. No escribas código todavía.
```

5. Sigue con N1 en `docs/FASES-PLATAFORMA.md`.

Usa datos ficticios en las pruebas. Las llaves van solo en `.env`, nunca en el chat.
