ALTER TABLE items DROP CONSTRAINT items_slot_check;
ALTER TABLE items ADD CONSTRAINT items_slot_check CHECK (slot IN ('head','top','bottom','shoes','accessory','full_skin'));
