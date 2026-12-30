# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.357'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.357/aviary_v1.0.357_darwin_arm64.tar.gz'
      sha256 '7c96e58f0880c02e12ab6c0ff7f10b92f8ca1519d877aaa6e8be21c2eb57a805'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.357/aviary_v1.0.357_darwin_amd64.tar.gz'
      sha256 '914fb7d48572e156b449a2a1922756929a655739a1a8cc90cc18a243346d90e6'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.357/aviary_v1.0.357_linux_arm64.tar.gz'
      sha256 '1ccb03c7e2e6ed5c600d50e0432854ff0527f880992271059302d11692ccce05'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.357/aviary_v1.0.357_linux_amd64.tar.gz'
      sha256 '159b86d5164dcb4755dfdac52b6c6638f61c9f363d78e57ca54304c6b7f8f93c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
