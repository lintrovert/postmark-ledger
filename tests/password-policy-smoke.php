<?php
declare(strict_types=1);
require __DIR__.'/../backend/lib/password-policy.php';
$cases=json_decode(file_get_contents(__DIR__.'/password-policy-cases.json'),true,32,JSON_THROW_ON_ERROR);
$cases[]= [str_repeat('a',71).'1',true];$cases[]= [str_repeat('a',72).'1',false];
$cases[]= [str_repeat('é',35).'A1',true];$cases[]= [str_repeat('é',36).'A',false];
$cases[]= ["abcdef1\xc3\x28",false];
foreach($cases as $i=>[$value,$expected])if(qsl_password_valid($value)!==$expected)throw new RuntimeException('Password policy case '.$i.' failed');
echo 'PASS: '.count($cases).' password policy cases, six category pairs, Unicode character/byte boundaries and invalid inputs.'.PHP_EOL;
