-- +goose Up
-- Nome público: SCAP — Central Administrativa de Prefeituras (ponto de
-- virada, ADR 086). Só troca o padrão de fábrica ainda gravado: uma
-- instalação que já personalizou o nome ou a descrição permanece como está.

UPDATE branding_settings
   SET app_name = 'SCAP', updated_at = now()
 WHERE app_name = 'Projeto Nova';

UPDATE branding_settings
   SET org_name = 'SCAP', updated_at = now()
 WHERE org_name = 'Projeto Nova';

UPDATE branding_settings
   SET app_description = 'Central Administrativa de Prefeituras: processo eletrônico, ouvidoria, transparência e gestão administrativa.',
       updated_at = now()
 WHERE app_description = 'Gestão de produtos e serviços no ITIL 5: incidente, requisição, problema, mudança e projeto.';

-- +goose Down
UPDATE branding_settings
   SET app_name = 'Projeto Nova', updated_at = now()
 WHERE app_name = 'SCAP';

UPDATE branding_settings
   SET org_name = 'Projeto Nova', updated_at = now()
 WHERE org_name = 'SCAP';

UPDATE branding_settings
   SET app_description = 'Gestão de produtos e serviços no ITIL 5: incidente, requisição, problema, mudança e projeto.',
       updated_at = now()
 WHERE app_description = 'Central Administrativa de Prefeituras: processo eletrônico, ouvidoria, transparência e gestão administrativa.';
