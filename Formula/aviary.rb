# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.50'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.50/aviary_v1.0.50_darwin_arm64.tar.gz'
      sha256 'fe63ade6f5c2194bc6ec0923346e30b8e500b39ee0ae86a432d66f7187db1ffb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.50/aviary_v1.0.50_darwin_amd64.tar.gz'
      sha256 '365d2532cbc8eeb5868008f8f8f1693427d42288a279f90c603bec11038e0d75'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.50/aviary_v1.0.50_linux_arm64.tar.gz'
      sha256 'f29b49a622da5b8c8ab78bef83844c5ba771646565cf849d20c69cdf1594d85c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.50/aviary_v1.0.50_linux_amd64.tar.gz'
      sha256 '1472b1280809c864d785dcc4b1bfadc6ba61cf5ccd094dc8a0bbc01a8ffaa4bc'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
