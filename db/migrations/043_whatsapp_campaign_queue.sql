-- Blank sender IDs identify campaigns created by the retired synchronous sender.
ALTER TABLE whatsapp_campaigns ADD COLUMN sender_phone_id TEXT NOT NULL DEFAULT '';
CREATE INDEX whatsapp_campaign_pending ON whatsapp_messages(id)
    WHERE campaign_id IS NOT NULL AND status='queued';
