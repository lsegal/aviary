# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.63'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.63/aviary_v1.0.63_darwin_arm64.tar.gz'
      sha256 'ff0f8620a82034b0b7b3472b6b075779c7230314720a45bf89c6af603f95f5a2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.63/aviary_v1.0.63_darwin_amd64.tar.gz'
      sha256 '801298a2fbcf7d7773138383361fb531d5778b93fa9367010a12bc16e5bff98f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.63/aviary_v1.0.63_linux_arm64.tar.gz'
      sha256 '25b418edc67c1143c64d7491a2d82b21b8fc6aee99535f3b6506bfa43940bffa'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.63/aviary_v1.0.63_linux_amd64.tar.gz'
      sha256 'c93032ba8313fd3301e267da96fc163cc633385a49e1c6c3128fbfd4b235796c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
