-- Development seed data. NOT a migration: never run this in production.
-- Idempotent: running it twice changes nothing.
INSERT INTO products (id, name, description, price_satang, stock) VALUES
    ('p1', 'Wireless Headphones', 'Bluetooth, noise cancelling', 189000,  5),
    ('p2', 'Wired Earbuds',       '3.5mm jack',                   29000,  0),
    ('p3', 'USB-C Charger',       '65W fast charging',            99000, 12)
ON CONFLICT (id) DO NOTHING;
