# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.155'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.155/aviary_v1.0.155_darwin_arm64.tar.gz'
      sha256 'b3ad41706441e1f4c3aa181b33a1a3155c927e2766f6b470c66b05d724236917'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.155/aviary_v1.0.155_darwin_amd64.tar.gz'
      sha256 'f36da00df8070269bde48dc2dd9610fe9e67aabfd29a527a2599dbf78cbef117'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.155/aviary_v1.0.155_linux_arm64.tar.gz'
      sha256 '8b95cfa129fbe1d773ff35f7245442a2820a3dae1722299787d1f6e5ceee393c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.155/aviary_v1.0.155_linux_amd64.tar.gz'
      sha256 '718c41c361512d6d5053b1a5b78e3b07edd89e344cce72763180d0b3ff597817'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
