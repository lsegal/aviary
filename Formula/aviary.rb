# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.186'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.186/aviary_v1.0.186_darwin_arm64.tar.gz'
      sha256 '5441178b9db2ec158ff8d74b8e8f40692051236323da0c41a0bc2831f737ef13'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.186/aviary_v1.0.186_darwin_amd64.tar.gz'
      sha256 '98aa6efd76e5eb58a365f635a68da026171ec085f219a6283e66fac6ec6cbc28'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.186/aviary_v1.0.186_linux_arm64.tar.gz'
      sha256 '85ae51f759eb5033d66f04e8e14d310768f7928b37de4beda3fff8baa084b2e9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.186/aviary_v1.0.186_linux_amd64.tar.gz'
      sha256 '5e381f5a3a77b69a6bdb4b88e1b73c369133df5fbed23f764deaf5c73ae8ec7c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
