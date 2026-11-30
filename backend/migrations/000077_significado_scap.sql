-- +goose Up
-- SCAP significa Sistema Central de Administração Pública. A descrição de
-- fábrica gravada pela 000076 passa a dizer isso; a que já foi
-- personalizada pela instalação permanece como está.

UPDATE branding_settings
   SET app_description = 'Sistema Central de Administração Pública: processo eletrônico, ouvidoria, transparência, bens, compras, pessoas, finanças e tributação numa plataforma só.',
       updated_at = now()
 WHERE app_description = 'Central Administrativa de Prefeituras: processo eletrônico, ouvidoria, transparência e gestão administrativa.';

-- +goose Down
UPDATE branding_settings
   SET app_description = 'Central Administrativa de Prefeituras: processo eletrônico, ouvidoria, transparência e gestão administrativa.',
       updated_at = now()
 WHERE app_description = 'Sistema Central de Administração Pública: processo eletrônico, ouvidoria, transparência, bens, compras, pessoas, finanças e tributação numa plataforma só.';
