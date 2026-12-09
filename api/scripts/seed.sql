-- Development seed data. NOT a migration: never run this in production.
-- Idempotent: running it twice changes nothing.
--
-- The rows are chosen so each one exercises something testable:
--   stock 0 / 1 / large    -> in_stock filter, cart quantity vs stock check
--   price 1 / 100,000,000  -> the lowest and highest prices the domain allows
--   same word, other case  -> case-insensitive search
--   %, _ and \ in text     -> these must match as ordinary characters
--   Thai text              -> search over multi-byte characters
--   many "Cable" rows      -> paging (more than one page at a small limit)
-- IDs are short and fixed on purpose; production IDs are server-made (p_ + hex).
INSERT INTO products (id, name, description, price_satang, stock) VALUES
    ('p1',  'Wireless Headphones', 'Bluetooth, noise cancelling', 189000,  5),
    ('p2',  'Wired Earbuds',       '3.5mm jack',                   29000,  0),
    ('p3',  'USB-C Charger',       '65W fast charging',            99000, 12),

    -- Cheap and expensive edges; one unit left.
    ('p4',  'Sticker Pack',        'Five vinyl stickers',              1, 500),
    ('p5',  'Studio Monitor Pair', 'Reference speakers, 100% flat response', 100000000, 1),
    ('p6',  'Mechanical Keyboard', 'Hot-swappable switches, 75% layout', 259000, 8),
    ('p7',  'Gaming Mouse',        'Wireless, 26000 DPI',         149000, 20),
    ('p8',  'Webcam 1080p',        'Autofocus, built-in microphone', 119000, 0),
    ('p9',  'Laptop Stand',        'Aluminium, folds flat',        79000, 15),
    ('p10', 'Portable SSD 1TB',    'USB 3.2, up to 1050 MB/s',    229000, 3),

    -- Same words in other cases: search "usb" must find all of these.
    ('p11', 'USB Hub 4-Port',      'usb 3.0 hub with LED',         39000, 30),
    ('p12', 'usb flash drive',     '64GB, lowercase name',         25000, 100),

    -- LIKE wildcards and backslash are plain characters.
    ('p13', '100% Cotton Tote',    'Snake_case bag, not a pattern', 45000, 40),
    ('p14', 'Cable Tidy A_B',      'Path C:\temp\cables label',    15000, 25),

    -- Thai names and descriptions.
    ('p15', 'หูฟังบลูทูธ',          'หูฟังไร้สาย เสียงชัด',          159000, 7),
    ('p16', 'สายชาร์จ USB-C',       'ยาว 2 เมตร ชาร์จเร็ว',           29000, 0),

    -- Many "Cable" rows, to page through.
    ('p17', 'HDMI Cable 1m',       'High speed, 4K',               19000, 60),
    ('p18', 'HDMI Cable 2m',       'High speed, 4K',               25000, 45),
    ('p19', 'HDMI Cable 5m',       'High speed, 4K',               45000, 0),
    ('p20', 'USB-C Cable 1m',      'Charging and data',            19000, 80),
    ('p21', 'USB-C Cable 2m',      'Charging and data',            25000, 70),
    ('p22', 'Ethernet Cable 3m',   'Cat6, shielded',               22000, 35),
    ('p23', 'Audio Cable 3.5mm',   'Aux, gold plated',             12000, 0),
    ('p24', 'Power Strip',         'Six outlets, surge protection', 69000, 18)
ON CONFLICT (id) DO NOTHING;
