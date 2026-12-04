# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.80'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.80/aviary_v1.0.80_darwin_arm64.tar.gz'
      sha256 '7c53be40d970ad4f5f95d6b0303ef10c5ecb56d48a5e026625ccb65f7dd04dcc'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.80/aviary_v1.0.80_darwin_amd64.tar.gz'
      sha256 '0dcf3ae39ba34741d78818133ccf04bf06d3afa317e7735d2764ff2114a763ee'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.80/aviary_v1.0.80_linux_arm64.tar.gz'
      sha256 '7847b73b643c97b5dca3b7dca9ad136ffc33235ecb2cc4d69cc6d7e54e2abdc1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.80/aviary_v1.0.80_linux_amd64.tar.gz'
      sha256 '73be498a70d7a589401e555ea8145fe655c2d59bdee70204c340c6befe0fb4d9'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
