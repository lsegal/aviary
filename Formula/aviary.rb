# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.209'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.209/aviary_v1.0.209_darwin_arm64.tar.gz'
      sha256 'd0d78622a901eedb4a4e36a4b8c5d9faaa444efba31f8f2c09a8948322a7fe2d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.209/aviary_v1.0.209_darwin_amd64.tar.gz'
      sha256 'e8781c85a2f18dafe1616c3de0a5d7039cbb7da1ec8d81db820fedc9dfa51da2'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.209/aviary_v1.0.209_linux_arm64.tar.gz'
      sha256 '1977519d0fbe1ab635ca1bc25873f221811dd22fb790921337c4c2534ec7a8fc'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.209/aviary_v1.0.209_linux_amd64.tar.gz'
      sha256 'd5e522e85364e9235c8ef265ac220fc1c5ef0f612b65bb240bb3f5da3ea364c4'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
