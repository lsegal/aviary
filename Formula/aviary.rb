# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.241'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.241/aviary_v1.0.241_darwin_arm64.tar.gz'
      sha256 '8f4d7391a371f18e2b89ec92def50549913a49b99ae42dcb706223abcbec2b87'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.241/aviary_v1.0.241_darwin_amd64.tar.gz'
      sha256 'aa5793bbc6e61b6c2e4b96d357d0292b49ce7c5fd33a8cf997ab7c18c1e3f829'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.241/aviary_v1.0.241_linux_arm64.tar.gz'
      sha256 '51721e0d7500f9663d211994f63cd7ed280e41b82a7fcc7b49de2b022cf34e3b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.241/aviary_v1.0.241_linux_amd64.tar.gz'
      sha256 '91000483df45341bf008f97e8ff469bac6da8f697661feaad697913eb4bed69f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
