<?php
declare(strict_types=1);

final class QslOperationsLock {
    private $handle;

    public function __construct(string $root, bool $exclusive = false) {
        $path=$root.'/backend/.operations-lock.php';
        if(is_link($path))throw new RuntimeException('QSL_MAINTENANCE_LOCK_INVALID');
        $existing=is_file($path);
        $this->handle=@fopen($path,$existing&&!$exclusive?'rb':'c+');
        if(!$this->handle)throw new RuntimeException('QSL_MAINTENANCE_LOCK_UNAVAILABLE');
        if(!flock($this->handle,($exclusive?LOCK_EX:LOCK_SH)|LOCK_NB)) {
            fclose($this->handle);$this->handle=null;
            throw new RuntimeException('QSL_MAINTENANCE_BUSY');
        }
        if(!$existing)@chmod($path,0600);
    }

    public function __destruct() {
        if(is_resource($this->handle)){flock($this->handle,LOCK_UN);fclose($this->handle);}
    }
}
