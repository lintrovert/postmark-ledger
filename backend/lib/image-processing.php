<?php
declare(strict_types=1);
function qsl_image_bytes($image, int $maxSide): string
{
    $width = imagesx($image); $height = imagesy($image);
    $ratio = min(1, $maxSide / max($width, $height));
    $target = imagecreatetruecolor(max(1, (int) round($width * $ratio)), max(1, (int) round($height * $ratio)));
    imagefill($target, 0, 0, imagecolorallocate($target, 255, 255, 255));
    imagecopyresampled($target, $image, 0, 0, 0, 0, imagesx($target), imagesy($target), $width, $height);
    ob_start();
    imagejpeg($target, null, 88);
    $bytes = ob_get_clean();
    imagedestroy($target);
    return $bytes;
}

function normalize_qsl_image(string $path): array
{
    if (!extension_loaded('gd')) { throw new RuntimeException('上传图片需要启用 PHP GD 扩展。'); }
    $info = @getimagesize($path);
    if (!$info || !in_array($info[2], [IMAGETYPE_JPEG, IMAGETYPE_PNG, IMAGETYPE_WEBP], true) || $info[0] * $info[1] > 16000000 || max($info[0], $info[1]) > 10000) {
        throw new InvalidArgumentException('仅支持 JPEG、PNG、WebP 图片，最多 1600 万像素。');
    }
    $image = @imagecreatefromstring(file_get_contents($path));
    if (!$image) { throw new InvalidArgumentException('图片损坏，无法读取。'); }
    try {
        if ($info[2] === IMAGETYPE_JPEG && function_exists('exif_read_data')) {
            $exif = @exif_read_data($path);
            $orientation = (int) ($exif['Orientation'] ?? 1);
            if (in_array($orientation, [2, 4, 5, 7], true)) { imageflip($image, IMG_FLIP_HORIZONTAL); }
            $angle = [3 => 180, 4 => 180, 5 => 90, 6 => -90, 7 => -90, 8 => 90][$orientation] ?? 0;
            if ($angle) { $rotated = imagerotate($image, $angle, 0); imagedestroy($image); $image = $rotated; }
        }
        $full = qsl_image_bytes($image, 2400);
        $size = getimagesizefromstring($full);
        return ['data' => $full, 'thumb' => qsl_image_bytes($image, 400), 'width' => $size[0], 'height' => $size[1]];
    } finally { imagedestroy($image); }
}
