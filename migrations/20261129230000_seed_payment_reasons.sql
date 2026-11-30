-- +goose Up
INSERT INTO "payment_reasons" ("title", "kind", "emoji", "sort_order") VALUES
    ('Продукты',    'OUTCOME', '🛒', 10),
    ('Транспорт',   'OUTCOME', '🚌', 20),
    ('Развлечения', 'OUTCOME', '🎉', 30),
    ('Здоровье',    'OUTCOME', '💊', 40),
    ('Подписка',    'OUTCOME', '📺', 50),
    ('Коммуналка',  'OUTCOME', '💡', 60),
    ('Аренда',      'OUTCOME', '🏠', 70),
    ('Зарплата',    'INCOME',  '💰', 10),
    ('Доход',       'INCOME',  '💵', 20);

-- +goose Down
DELETE FROM "payment_reasons"
WHERE ("title", "kind") IN (
    ('Продукты', 'OUTCOME'), ('Транспорт', 'OUTCOME'), ('Развлечения', 'OUTCOME'),
    ('Здоровье', 'OUTCOME'), ('Подписка', 'OUTCOME'), ('Коммуналка', 'OUTCOME'), ('Аренда', 'OUTCOME'),
    ('Зарплата', 'INCOME'), ('Доход', 'INCOME')
);
