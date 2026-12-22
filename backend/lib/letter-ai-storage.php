<?php
declare(strict_types=1);

require_once __DIR__.'/pooling.php';

// 只接收人工确认的表单和分配结果，不保存聊天原文、候选或模型响应。
function letter_ai_create(PDO $pdo, array $input): array {
    $draft = $input['ai_draft'] ?? null;
    if (!is_array($draft) || ($draft['confirmed'] ?? false) !== true) {
        throw new InvalidArgumentException('请先核对并确认助手草稿。');
    }
    $id = $draft['id'] ?? '';
    if (!is_string($id) || !preg_match('/^(\d{8})([0-9a-f]{20})$/D', $id, $parts)) {
        throw new InvalidArgumentException('草稿编号无效。');
    }
    $data = postmark_input($input);
    if ($data['record_kind'] !== 'postmark' || $data['sent_date'] || ($input['destination_scope'] ?? 'domestic') === 'existing') {
        throw new InvalidArgumentException('助手仅建立待寄出的求戳信，请建单后再登记寄出。');
    }
    if ($data['address'] === '' || $data['requested_postmark'] === '') {
        throw new InvalidArgumentException('请核实收件地址和所求邮戳。');
    }
    $items = $draft['items'] ?? null;
    if (!is_array($items) || !$items || !array_is_list($items) || count($items)>50) {
        throw new InvalidArgumentException('请填写 1 至 50 行明细。');
    }
    $quantity = 0;
    foreach ($items as $item) {
        if (!is_array($item) || empty($item['stamp_name'])) throw new InvalidArgumentException('请填写每行的戳名。');
        $quantity += pool_quantity($item['quantity'] ?? null);
    }
    if ($quantity !== ($draft['total_quantity'] ?? null) || $quantity > 1000) {
        throw new InvalidArgumentException('明细合计与确认的总数不符，或超过 1000 件。');
    }
    // 利用现有单号唯一索引，重试沿用草稿日期和随机后缀，跨午夜和并发提交也只创建一次。
    $no = 'PM-'.$parts[1].'-'.strtoupper($parts[2]);
    $pdo->beginTransaction();
    try {
        try {
            $letterId = postmark_insert($pdo, $data, $no);
        } catch (PDOException $e) {
            if (($e->errorInfo[1] ?? null) !== 1062) throw $e;
            throw new PostmarkConflict("此草稿已建单 {$no}，请返回列表查看，后续修改请在原单保存。");
        }
        postmark_save_destination($pdo, $letterId, $input, null);
        pool_write($pdo, $letterId, [
            'revision'=>1, 'items'=>$items, 'members'=>$draft['members'] ?? [],
            'plan'=>['stamp_type'=>$draft['plan']['stamp_type'] ?? '求戳']
        ]);
        $saved = postmark_get($pdo, $letterId);
        $pdo->commit();
        return $saved;
    } catch (Throwable $e) {
        if ($pdo->inTransaction()) $pdo->rollBack();
        throw $e;
    }
}
