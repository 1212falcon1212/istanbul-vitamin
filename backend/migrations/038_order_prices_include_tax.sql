-- Yeni siparişlerde fiyatlar KDV dahildir. Eski kayıtlarda KDV üste eklendiği için 0 kalır;
-- fatura hesabı bu alana göre ayrılır.
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'orders' AND column_name = 'prices_include_tax'), 'SELECT 1', 'ALTER TABLE orders ADD COLUMN prices_include_tax BOOLEAN NOT NULL DEFAULT 0');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
-- Hızlı kargo ücreti artık yönetim panelinden değiştirilebilir.
INSERT IGNORE INTO settings (`key`, `value`, `group`) VALUES ('express_cargo_fee', '59.90', 'shipping');
