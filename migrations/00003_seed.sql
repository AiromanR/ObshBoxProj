-- +goose Up

INSERT INTO dormitories (id, name, address, university, photo_url, created_at) VALUES
    (1, 'Общежитие №2', 'ул. Коминтерна, 11', 'Уральский федеральный университет (УрФУ)', '/uploads/seed/dorm2.jpg', NOW() - INTERVAL '90 days'),
    (2, 'Общежитие №5', 'ул. Первомайская, 73', 'ГАПОУ СО «ЕКТС»', '/uploads/seed/dorm5.jpg', NOW() - INTERVAL '60 days'),
    (3, 'Общежитие №8', 'ул. Комсомольская, 70', 'Уральский федеральный университет (УрФУ)', '/uploads/seed/dorm8.jpg', NOW() - INTERVAL '45 days')
ON CONFLICT (id) DO NOTHING;
SELECT setval(pg_get_serial_sequence('dormitories', 'id'), (SELECT MAX(id) FROM dormitories));

INSERT INTO categories (id, name, slug) VALUES
    (1, 'Бытовая техника', 'appliances'),
    (2, 'Электроника', 'electronics'),
    (3, 'Мебель', 'furniture'),
    (4, 'Учебники и литература', 'books'),
    (5, 'Инструменты', 'tools'),
    (6, 'Спорт и хобби', 'sports'),
    (7, 'Другое', 'other')
ON CONFLICT (id) DO NOTHING;
SELECT setval(pg_get_serial_sequence('categories', 'id'), (SELECT MAX(id) FROM categories));

INSERT INTO users (id, vk_id, full_name, avatar_url, role, default_dormitory_id, dorm_popup_shown, created_at) VALUES
    (1, 900000000001, 'Иван Петров', NULL, 'user', 1, TRUE, NOW() - INTERVAL '80 days'),
    (2, 900000000002, 'Мария Иванова', NULL, 'moderator', NULL, FALSE, NOW() - INTERVAL '75 days'),
    (3, 900000000003, 'Алексей Смирнов', NULL, 'admin', 2, TRUE, NOW() - INTERVAL '120 days'),
    (4, 900000000004, 'Дарья Козлова', NULL, 'user', 1, FALSE, NOW() - INTERVAL '20 days')
ON CONFLICT (vk_id) DO NOTHING;
SELECT setval(pg_get_serial_sequence('users', 'id'), (SELECT MAX(id) FROM users));

INSERT INTO listings (id, author_id, dormitory_id, category_id, title, description, deal_type, price, status, created_at, updated_at) VALUES
    (1, 1, 1, 1, 'Микроволновка Samsung', 'Работает отлично, греет быстро. Продажа в связи с выселением. Можно посмотреть и проверить в 431 вечером.', 'sale', 2500.00, 'active', NOW() - INTERVAL '2 hours', NOW() - INTERVAL '2 hours'),
    (2, 1, 1, 4, 'Учебники 1 курс', 'Комплект учебников по математике и информатике для первого курса. Отдам бесплатно за полчаса до заселения.', 'free', NULL, 'active', NOW() - INTERVAL '5 hours', NOW() - INTERVAL '5 hours'),
    (3, 4, 1, 5, 'Шуруповёрт на 2 дня', 'Аккумуляторный шуруповёрт Bosch с двумя батареями. Отдаю в аренду на выходные, залог не требуется.', 'rent', 200.00, 'active', NOW() - INTERVAL '1 day', NOW() - INTERVAL '1 day'),
    (4, 4, 1, 2, 'Монитор 24 дюйма (обмен)', 'Обменяю монитор 24" 1080p на внешний жёсткий диск от 1 ТБ или клавиатуру с мышью.', 'barter', NULL, 'active', NOW() - INTERVAL '2 days', NOW() - INTERVAL '2 days'),
    (5, 1, 1, 3, 'Стеллаж деревянный', 'Небольшой стеллаж 80x30x150 см. Уже забронирован для соседа, публикация оставлена до самовывоза.', 'sale', 800.00, 'reserved', NOW() - INTERVAL '4 days', NOW() - INTERVAL '12 hours'),
    (6, 1, 1, 6, 'Гантели 2x5 кг', 'Виниловые гантели. Вещь продана и передана покупателю.', 'sale', 600.00, 'completed', NOW() - INTERVAL '10 days', NOW() - INTERVAL '7 days'),
    (7, 2, 2, 1, 'Электрочайник Scarlett', 'Чайник 1.7 л, автоотключение работает, фильтр чистый. Передаю в корпусе №5.', 'sale', 450.00, 'active', NOW() - INTERVAL '3 hours', NOW() - INTERVAL '3 hours'),
    (8, 4, 2, 2, 'Проводной игровой набор', 'Клавиатура с подсветкой и мышь. Спам-объявление для проверки снятия модератором.', 'sale', 300.00, 'removed', NOW() - INTERVAL '6 days', NOW() - INTERVAL '5 days'),
    (9, 1, 3, 3, 'Письменный стол', 'Продаю стол с ящиком в общежитии №8. Самовывоз из комнаты 215, разборка несложная.', 'sale', 1200.00, 'active', NOW() - INTERVAL '8 hours', NOW() - INTERVAL '8 hours')
ON CONFLICT (id) DO NOTHING;
SELECT setval(pg_get_serial_sequence('listings', 'id'), (SELECT MAX(id) FROM listings));

INSERT INTO listing_photos (id, listing_id, file_path, sort_order) VALUES
    (1, 1, '/uploads/seed/microwave_1.jpg', 0),
    (2, 1, '/uploads/seed/microwave_2.jpg', 1),
    (3, 2, '/uploads/seed/books.jpg', 0),
    (4, 3, '/uploads/seed/drill.jpg', 0),
    (5, 4, '/uploads/seed/monitor.jpg', 0),
    (6, 5, '/uploads/seed/shelf.jpg', 0),
    (7, 7, '/uploads/seed/kettle.jpg', 0),
    (8, 9, '/uploads/seed/desk.jpg', 0)
ON CONFLICT (id) DO NOTHING;
SELECT setval(pg_get_serial_sequence('listing_photos', 'id'), (SELECT MAX(id) FROM listing_photos));

INSERT INTO dormitory_requests (id, user_id, name, address, university, photo_url, status, admin_comment, created_at) VALUES
    (1, 1, 'Общежитие №3', 'ул. Мира, 21', 'Уральский федеральный университет (УрФУ)', NULL, 'pending', NULL, NOW() - INTERVAL '1 day'),
    (2, 4, 'Студенческий корпус №12', 'ул. Восточная, 184', 'ГАПОУ СО «ЕКТС»', NULL, 'pending', NULL, NOW() - INTERVAL '3 hours')
ON CONFLICT (id) DO NOTHING;
SELECT setval(pg_get_serial_sequence('dormitory_requests', 'id'), (SELECT MAX(id) FROM dormitory_requests));

INSERT INTO notifications (id, user_id, message, is_read, created_at) VALUES
    (1, 1, 'Добро пожаловать в ObshBox! Выберите общежитие по умолчанию в профиле, чтобы быстрее находить соседей.', TRUE, NOW() - INTERVAL '10 days'),
    (2, 1, 'Объявление «Гантели 2x5 кг» переведено в статус «Завершено».', FALSE, NOW() - INTERVAL '7 days')
ON CONFLICT (id) DO NOTHING;
SELECT setval(pg_get_serial_sequence('notifications', 'id'), (SELECT MAX(id) FROM notifications));

-- +goose Down
DELETE FROM notifications WHERE id IN (1, 2);
DELETE FROM dormitory_requests WHERE id IN (1, 2);
DELETE FROM listing_photos WHERE id BETWEEN 1 AND 8;
DELETE FROM listings WHERE id BETWEEN 1 AND 9;
DELETE FROM users WHERE vk_id BETWEEN 900000000001 AND 900000000004;
DELETE FROM categories WHERE id BETWEEN 1 AND 7;
DELETE FROM dormitories WHERE id IN (1, 2, 3);