<?php
declare(strict_types=1);

function postmark_office_book(PDO $pdo, array $input): array {
    $query = $input['query'] ?? '';
    $page = $input['page'] ?? 1;
    if (!is_string($query) || mb_strlen($query) > 200 || str_contains($query, "\0")
        || !is_int($page) || $page < 1 || $page > 1000000) {
        throw new InvalidArgumentException('请输入有效页码，搜索内容最多 200 字。');
    }
    // Keep branches with the same name separate, including long addresses.
    // Prefer the latest saved letter with a postcode at this location.
    $sql = "SELECT l.institution_name AS name, l.address, l.postal_code
        FROM (
            SELECT MAX(id) AS last_use,
                COALESCE(MAX(CASE WHEN postal_code <> '' THEN id END), MAX(id)) AS source_id
            FROM postmark_letters
            WHERE record_kind='postmark' AND TRIM(address) <> '' AND TRIM(institution_name) <> ''
            GROUP BY institution_name, SHA2(TRIM(address),256)
        ) offices JOIN postmark_letters l ON l.id=offices.source_id";
    $params = [];
    if (trim($query) !== '') {
        $match = '%'.strtr(trim($query), ['!'=>'!!', '%'=>'!%', '_'=>'!_']).'%';
        $sql .= " WHERE l.institution_name LIKE ? ESCAPE '!' OR l.address LIKE ? ESCAPE '!' OR l.postal_code LIKE ? ESCAPE '!'";
        $params = [$match, $match, $match];
    }
    $size = 10;
    $stmt = $pdo->prepare($sql.' ORDER BY offices.last_use DESC LIMIT '.($size+1).' OFFSET '.(($page-1)*$size));
    $stmt->execute($params);
    $rows = $stmt->fetchAll(PDO::FETCH_ASSOC);
    return ['rows'=>array_slice($rows, 0, $size), 'has_more'=>count($rows) > $size];
}
