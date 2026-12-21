# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.269'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.269/aviary_v1.0.269_darwin_arm64.tar.gz'
      sha256 'bb0192c0c3fe19085164f63438c7dc5da0d236d0b27051cbae9a5cd99df487da'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.269/aviary_v1.0.269_darwin_amd64.tar.gz'
      sha256 '79d22ccc8515fb1589854f12ed3c9366ab7baa066678e7a973f184bcb82cebc5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.269/aviary_v1.0.269_linux_arm64.tar.gz'
      sha256 'bb30550d93ddeef230d50c1a3e84b5a91983ea4293fe78c24ec28936bea23852'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.269/aviary_v1.0.269_linux_amd64.tar.gz'
      sha256 '62e8c577a496e9c12d263e47dd603d2741ecfc3d21f7d272ceadcd1c37e6e250'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
