# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.77'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.77/aviary_v1.0.77_darwin_arm64.tar.gz'
      sha256 '21722252c68256a691de343e1f4b8de06d0b9558bef8f19c97f2369b3f436082'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.77/aviary_v1.0.77_darwin_amd64.tar.gz'
      sha256 'bab872a28e10e9a929a3b96ca15e23e50656d2d5524325873a6f5bb6f7fa6ea5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.77/aviary_v1.0.77_linux_arm64.tar.gz'
      sha256 'a26b2e88bdcd8a0268f969091c401e10430aa151586f571390683119c44cec2d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.77/aviary_v1.0.77_linux_amd64.tar.gz'
      sha256 '854ea7a13a9b7b4e4c3ec2c102c99c5ab297c9718c9dc763057d2462deda44a5'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
