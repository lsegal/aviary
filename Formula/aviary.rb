# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.94'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.94/aviary_v1.0.94_darwin_arm64.tar.gz'
      sha256 '7a0cfcc92f255c65fd9e8a6d0f4b1d54d457e318d63041ec18378e3321e45ff6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.94/aviary_v1.0.94_darwin_amd64.tar.gz'
      sha256 'b603bc6cf7f6a91e89e97281e051243e7cd63ceb960548251a12d1d84d16771b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.94/aviary_v1.0.94_linux_arm64.tar.gz'
      sha256 'b922faaefd068c50a7f67883131c4ab50947492fcfdb54fc2dc8eef3c084bdcf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.94/aviary_v1.0.94_linux_amd64.tar.gz'
      sha256 '051742a63ddd8c22107e00a685ac6f3332cbb8378f64b861ccb3624578eebf69'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
