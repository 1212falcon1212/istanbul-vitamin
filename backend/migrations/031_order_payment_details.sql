-- 006 yeni kurulumlarda payment_status kolonunu ENUM olarak açar; eski veritabanlarında kolon yoktur.
-- Bu yüzden her adım yalnızca eksikse uygulanır.
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'orders' AND column_name = 'payment_status'), "ALTER TABLE orders MODIFY COLUMN payment_status VARCHAR(24) DEFAULT 'pending'", "ALTER TABLE orders ADD COLUMN payment_status VARCHAR(24) DEFAULT 'pending'");
PREPARE stmt FROM @ddl;
EXECUTE stmt;
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'orders' AND column_name = 'payment_card_last_four'), 'SELECT 1', 'ALTER TABLE orders ADD COLUMN payment_card_last_four VARCHAR(4) NULL');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'orders' AND column_name = 'receipt_submitted_at'), 'SELECT 1', 'ALTER TABLE orders ADD COLUMN receipt_submitted_at DATETIME(3) NULL');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
SET @ddl = IF(EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'orders' AND column_name = 'payment_confirmed_at'), 'SELECT 1', 'ALTER TABLE orders ADD COLUMN payment_confirmed_at DATETIME(3) NULL');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
UPDATE orders SET payment_status = CASE WHEN payment_id LIKE 'DEV-%' THEN 'test' ELSE 'paid' END WHERE payment_id IS NOT NULL AND payment_id <> '';
CREATE TABLE IF NOT EXISTS order_receipts (
 order_id BIGINT UNSIGNED PRIMARY KEY,
 data MEDIUMBLOB NOT NULL,
 content_type VARCHAR(50) NOT NULL,
 updated_at DATETIME(3) NULL,
 CONSTRAINT fk_order_receipts_order FOREIGN KEY (order_id) REFERENCES orders(id)
);
