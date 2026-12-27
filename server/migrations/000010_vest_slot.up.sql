-- Add the "vest" body-armour slot to the wardrobe. Players may equip one vest
-- (separate from head/top/bottom/shoes/accessory/full_skin), persisted exactly
-- like the other slots. equipped_outfit has no CHECK on slot (validated in Go),
-- and its (item_id, slot) FK follows items(id, slot), so widening the items
-- CHECK is sufficient.
ALTER TABLE items DROP CONSTRAINT items_slot_check;
ALTER TABLE items ADD CONSTRAINT items_slot_check CHECK (slot IN ('head','top','bottom','shoes','accessory','vest','full_skin'));
