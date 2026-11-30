# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.51'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.51/aviary_v1.0.51_darwin_arm64.tar.gz'
      sha256 '42617bf51e66e3322840c81694db167cf85fd07cc0adc5eed5cf52ecd6337002'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.51/aviary_v1.0.51_darwin_amd64.tar.gz'
      sha256 '272810c2e40f0ac1660b0dacb85e2fcfd8013208b38e27f7b39258f54ec7f09b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.51/aviary_v1.0.51_linux_arm64.tar.gz'
      sha256 'ec4212f8dc7eec3f17797e2e729ec37f49a9ce276da6d5c07c45537b864e56e8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.51/aviary_v1.0.51_linux_amd64.tar.gz'
      sha256 '4c77f9e90ccd3e42745b7290807776e8b45a9041493bec55dbbba1111f95df01'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
